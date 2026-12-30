package diagnostics

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitize(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}
	in := "open " + filepath.Join(home, "secret-ws", "manifest.json") + " failed with Bearer supersecrettoken123 and Basic dXNlcjpwYXNz"
	got := Sanitize(in)
	if strings.Contains(got, home) {
		t.Fatalf("expected home directory redacted, got: %q", got)
	}
	if !strings.Contains(got, "~") {
		t.Fatalf("expected ~ replacement, got: %q", got)
	}
	if strings.Contains(got, "supersecrettoken123") || strings.Contains(got, "dXNlcjpwYXNz") {
		t.Fatalf("expected auth tokens redacted, got: %q", got)
	}
	if !strings.Contains(got, "Bearer <REDACTED>") || !strings.Contains(got, "Basic <REDACTED>") {
		t.Fatalf("expected redacted markers, got: %q", got)
	}
}

func TestRotationAndCrashArchival(t *testing.T) {
	dir := t.TempDir()

	// Seed a crash log from a simulated previous session.
	crashPath := filepath.Join(dir, CrashFileName)
	if err := os.WriteFile(crashPath, []byte("panic: boom\ngoroutine 1 [running]:\nmain.go:42\n"), 0o600); err != nil {
		t.Fatalf("seed crash.log: %v", err)
	}

	m, err := NewManager(dir, "v0.9.0-test", 256, false, false)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer m.Close()

	st := m.Status()
	if !st.HasPreviousCrash {
		t.Fatal("expected HasPreviousCrash=true")
	}
	if !strings.Contains(st.PreviousCrashPreview, "panic: boom") {
		t.Fatalf("unexpected crash preview: %q", st.PreviousCrashPreview)
	}

	// Current crash.log must be truncated for the new session.
	curCrash, err := os.ReadFile(crashPath)
	if err != nil {
		t.Fatalf("read crash.log: %v", err)
	}
	if len(curCrash) != 0 {
		t.Fatalf("expected fresh crash.log to be empty, got %d bytes", len(curCrash))
	}

	// Trigger rotation past 256 bytes.
	for i := 0; i < 6; i++ {
		m.Logf("INFO", "test", "line %d %s", i, strings.Repeat("x", 60))
	}
	if _, err := os.Stat(filepath.Join(dir, RotatedLogFileName)); err != nil {
		t.Fatalf("expected rotated log file: %v", err)
	}

	// Frontend error clamping + summary formatting.
	m.ReportFrontendError("angular", strings.Repeat("E", maxFrontendBytes+100), "stack-here")
	summary := m.BuildSummary(SummaryMeta{
		Version:   "v0.9.0-test",
		GoVersion: "go1.26.5",
		OS:        "darwin",
		Arch:      "arm64",
	})
	for _, want := range []string{"### Pendulum Diagnostics", "v0.9.0-test", "### Last Crash Report", "panic: boom", "### Recent Logs", "(truncated)"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("expected %q in summary:\n%s", want, summary)
		}
	}

	// Dismiss clears HasPreviousCrash.
	if err := m.DismissCrash(); err != nil {
		t.Fatalf("DismissCrash: %v", err)
	}
	if m.Status().HasPreviousCrash {
		t.Fatal("expected HasPreviousCrash=false after DismissCrash")
	}
}
