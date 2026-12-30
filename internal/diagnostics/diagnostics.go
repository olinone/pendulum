package diagnostics

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const (
	LogFileName        = "pendulum.log"
	RotatedLogFileName = "pendulum.log.1"
	CrashFileName      = "crash.log"
	LastCrashFileName  = "crash-last.log"
	DefaultMaxLogBytes = int64(2 * 1024 * 1024) // 2 MiB
	maxFrontendBytes   = 8 * 1024               // 8 KiB
)

var (
	authHeaderRe = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{6,}`)

	defaultMu  sync.RWMutex
	defaultMgr *Manager
)

// Status describes local diagnostics logs and whether a previous crash report is waiting.
type Status struct {
	LogsDir              string `json:"logsDir"`
	LogSizeBytes         int64  `json:"logSizeBytes"`
	HasPreviousCrash     bool   `json:"hasPreviousCrash"`
	PreviousCrashPreview string `json:"previousCrashPreview"`
}

// SummaryMeta carries runtime metadata included in the copyable diagnostics summary.
type SummaryMeta struct {
	Version   string
	GoVersion string
	OS        string
	Arch      string
}

// Manager owns rotating log files and runtime crash output capture.
type Manager struct {
	mu           sync.Mutex
	logsDir      string
	version      string
	maxBytes     int64
	mirrorStderr bool
	logFile      *os.File
	logSize      int64
	crashFile    *os.File
}

// NewManager initializes logsDir, archives any previous non-empty crash.log to
// crash-last.log, opens a fresh rotating pendulum.log, and optionally binds
// runtime/debug.SetCrashOutput to crash.log.
func NewManager(
	logsDir string,
	version string,
	maxBytes int64,
	mirrorStderr bool,
	bindCrashOutput bool,
) (*Manager, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxLogBytes
	}
	if err := os.MkdirAll(logsDir, 0o700); err != nil {
		return nil, fmt.Errorf("create logs dir: %w", err)
	}

	// Preserve non-empty crash output from the previous session before truncating.
	crashPath := filepath.Join(logsDir, CrashFileName)
	if raw, err := os.ReadFile(crashPath); err == nil {
		if trimmed := strings.TrimSpace(string(raw)); trimmed != "" {
			lastCrashPath := filepath.Join(logsDir, LastCrashFileName)
			_ = os.WriteFile(lastCrashPath, []byte(trimmed+"\n"), 0o600)
		}
	}

	crashFile, err := os.OpenFile(crashPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open crash log: %w", err)
	}
	if bindCrashOutput {
		if err := debug.SetCrashOutput(crashFile, debug.CrashOptions{}); err != nil {
			_ = crashFile.Close()
			return nil, fmt.Errorf("set crash output: %w", err)
		}
	}

	logPath := filepath.Join(logsDir, LogFileName)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		_ = crashFile.Close()
		return nil, fmt.Errorf("open log file: %w", err)
	}
	var logSize int64
	if info, err := logFile.Stat(); err == nil {
		logSize = info.Size()
	}

	m := &Manager{
		logsDir:      logsDir,
		version:      version,
		maxBytes:     maxBytes,
		mirrorStderr: mirrorStderr,
		logFile:      logFile,
		logSize:      logSize,
		crashFile:    crashFile,
	}
	m.Logf("INFO", "app", "Pendulum %s started (%s/%s, %s)", version, runtime.GOOS, runtime.GOARCH, runtime.Version())
	return m, nil
}

// InitDefault initializes the package-level diagnostics manager and redirects
// Go's standard logger into it.
func InitDefault(logsDir, version string) error {
	m, err := NewManager(logsDir, version, DefaultMaxLogBytes, true, true)
	if err != nil {
		return err
	}
	defaultMu.Lock()
	if defaultMgr != nil {
		_ = defaultMgr.Close()
	}
	defaultMgr = m
	defaultMu.Unlock()

	log.SetFlags(log.LUTC | log.LstdFlags)
	log.SetOutput(m)
	return nil
}

// Default returns the package-level Manager, or nil if InitDefault was not called.
func Default() *Manager {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultMgr
}

// CloseDefault closes the package-level Manager if present.
func CloseDefault() {
	defaultMu.Lock()
	m := defaultMgr
	defaultMgr = nil
	defaultMu.Unlock()
	if m != nil {
		_ = m.Close()
	}
}

// Recover logs any panic from the calling goroutine with a stack trace.
func Recover(source string) {
	r := recover()
	if r == nil {
		return
	}
	stack := string(debug.Stack())
	if m := Default(); m != nil {
		m.Logf("PANIC", source, "%v\n%s", r, stack)
		return
	}
	log.Printf("[PANIC] [%s] %v\n%s", source, r, Sanitize(stack))
}

// Write implements io.Writer with size-based rotation (pendulum.log -> pendulum.log.1).
func (m *Manager) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.logFile == nil {
		return 0, os.ErrClosed
	}
	if m.maxBytes > 0 && m.logSize+int64(len(p)) > m.maxBytes && m.logSize > 0 {
		m.rotateLocked()
	}
	n, err := m.logFile.Write(p)
	m.logSize += int64(n)
	if m.mirrorStderr {
		_, _ = os.Stderr.Write(p)
	}
	return n, err
}

func (m *Manager) rotateLocked() {
	logPath := filepath.Join(m.logsDir, LogFileName)
	rotatedPath := filepath.Join(m.logsDir, RotatedLogFileName)
	_ = m.logFile.Close()
	_ = os.Remove(rotatedPath)
	_ = os.Rename(logPath, rotatedPath)
	next, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		m.logFile = nil
		m.logSize = 0
		return
	}
	m.logFile = next
	m.logSize = 0
}

// Logf writes a single sanitized, timestamped log entry.
func (m *Manager) Logf(level, source, format string, args ...any) {
	msg := Sanitize(fmt.Sprintf(format, args...))
	line := fmt.Sprintf("%s [%s] [%s] %s\n",
		time.Now().UTC().Format(time.RFC3339),
		strings.ToUpper(strings.TrimSpace(level)),
		strings.TrimSpace(source),
		strings.TrimRight(msg, "\r\n"),
	)
	_, _ = m.Write([]byte(line))
}

// ReportFrontendError sanitizes, clamps, and records an uncaught frontend error.
func (m *Manager) ReportFrontendError(source, message, stack string) {
	src := strings.TrimSpace(source)
	if src == "" {
		src = "frontend"
	}
	body := strings.TrimSpace(message)
	if st := strings.TrimSpace(stack); st != "" {
		if body != "" {
			body += "\n" + st
		} else {
			body = st
		}
	}
	if len(body) > maxFrontendBytes {
		body = body[:maxFrontendBytes] + "\n... (truncated)"
	}
	m.Logf("ERROR", "frontend:"+src, "%s", body)
}

// Status reports log directory info and any captured previous-session crash.
func (m *Manager) Status() Status {
	m.mu.Lock()
	size := m.logSize
	logsDir := m.logsDir
	m.mu.Unlock()

	if info, err := os.Stat(filepath.Join(logsDir, LogFileName)); err == nil {
		size = info.Size()
	}

	st := Status{
		LogsDir:      logsDir,
		LogSizeBytes: size,
	}
	if raw, err := os.ReadFile(filepath.Join(logsDir, LastCrashFileName)); err == nil {
		trimmed := strings.TrimSpace(Sanitize(string(raw)))
		if trimmed != "" {
			st.HasPreviousCrash = true
			st.PreviousCrashPreview = truncateLinesAndChars(trimmed, 20, 1500)
		}
	}
	return st
}

// DismissCrash deletes the archived previous-session crash report.
func (m *Manager) DismissCrash() error {
	err := os.Remove(filepath.Join(m.logsDir, LastCrashFileName))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// BuildSummary builds a sanitized Markdown diagnostics report suitable for pasting into an issue.
func (m *Manager) BuildSummary(meta SummaryMeta) string {
	var b strings.Builder
	b.WriteString("### Pendulum Diagnostics\n")
	fmt.Fprintf(&b, "- **Version:** %s\n", fallback(meta.Version, m.version))
	fmt.Fprintf(&b, "- **Runtime:** %s\n", fallback(meta.GoVersion, runtime.Version()))
	fmt.Fprintf(&b, "- **Platform:** %s/%s\n", fallback(meta.OS, runtime.GOOS), fallback(meta.Arch, runtime.GOARCH))

	if raw, err := os.ReadFile(filepath.Join(m.logsDir, LastCrashFileName)); err == nil {
		if trimmed := strings.TrimSpace(Sanitize(string(raw))); trimmed != "" {
			b.WriteString("\n### Last Crash Report\n```\n")
			b.WriteString(headLines(trimmed, 80))
			b.WriteString("\n```\n")
		}
	}

	if raw, err := os.ReadFile(filepath.Join(m.logsDir, LogFileName)); err == nil {
		if trimmed := strings.TrimSpace(Sanitize(string(raw))); trimmed != "" {
			b.WriteString("\n### Recent Logs\n```\n")
			b.WriteString(tailLines(trimmed, 60))
			b.WriteString("\n```\n")
		}
	}

	return b.String()
}

// Close closes the open log and crash output files.
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var firstErr error
	if m.logFile != nil {
		if err := m.logFile.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		m.logFile = nil
	}
	if m.crashFile != nil {
		if err := m.crashFile.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		m.crashFile = nil
	}
	return firstErr
}

// Sanitize redacts home directory paths and Authorization Bearer/Basic tokens.
func Sanitize(input string) string {
	out := input
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		out = strings.ReplaceAll(out, home, "~")
		if fwd := filepath.ToSlash(home); fwd != home {
			out = strings.ReplaceAll(out, fwd, "~")
		}
	}
	out = authHeaderRe.ReplaceAllStringFunc(out, func(match string) string {
		if idx := strings.IndexAny(match, " \t"); idx > 0 {
			return match[:idx] + " <REDACTED>"
		}
		return "<REDACTED>"
	})
	return out
}

func truncateLinesAndChars(text string, maxLines, maxChars int) string {
	s := headLines(text, maxLines)
	if len(s) > maxChars {
		return s[:maxChars] + "\n..."
	}
	return s
}

func headLines(text string, maxLines int) string {
	lines := strings.Split(text, "\n")
	if len(lines) <= maxLines {
		return text
	}
	return strings.Join(lines[:maxLines], "\n") + "\n... (truncated)"
}

func tailLines(text string, maxLines int) string {
	lines := strings.Split(text, "\n")
	if len(lines) <= maxLines {
		return text
	}
	return "... (truncated)\n" + strings.Join(lines[len(lines)-maxLines:], "\n")
}

func fallback(val, def string) string {
	if strings.TrimSpace(val) == "" {
		return def
	}
	return val
}
