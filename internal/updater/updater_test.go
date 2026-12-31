package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestParseChecksumsAndVerifySHA256(t *testing.T) {
	payload := []byte("hello pendulum updater")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	text := strings.Join([]string{
		hexSum + "  Pendulum-1.0.0-darwin-universal.dmg",
		strings.Repeat("a", 64) + " *subdir/Pendulum-1.0.0-windows-amd64-installer.exe",
		"not-a-checksum line",
		"",
	}, "\n")

	parsed := ParseChecksums(strings.NewReader(text))
	if parsed["Pendulum-1.0.0-darwin-universal.dmg"] != hexSum {
		t.Fatalf("missing darwin checksum: %+v", parsed)
	}
	if parsed["Pendulum-1.0.0-windows-amd64-installer.exe"] != strings.Repeat("a", 64) {
		t.Fatalf("missing windows checksum: %+v", parsed)
	}

	file := filepath.Join(t.TempDir(), "test.bin")
	if err := os.WriteFile(file, payload, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := VerifySHA256(file, strings.ToUpper(hexSum)); err != nil {
		t.Fatalf("expected VerifySHA256 pass, got: %v", err)
	}
	if err := VerifySHA256(file, strings.Repeat("0", 64)); err == nil {
		t.Fatal("expected VerifySHA256 mismatch error")
	}
}

func TestSelectAssets(t *testing.T) {
	assets := []Asset{
		{Name: "checksums.txt", BrowserDownloadURL: "https://example.com/checksums.txt"},
		{Name: "Pendulum-1.2.0-darwin-universal.dmg", BrowserDownloadURL: "https://example.com/mac.dmg"},
		{Name: "pendulum-cli-1.2.0-windows-amd64.zip", BrowserDownloadURL: "https://example.com/win-cli.zip"},
		{Name: "Pendulum-1.2.0-windows-amd64-installer.exe", BrowserDownloadURL: "https://example.com/win-setup.exe"},
		{Name: "Pendulum-1.2.0-windows-amd64.zip", BrowserDownloadURL: "https://example.com/win-portable.zip"},
		{Name: "pendulum_1.2.0_amd64.deb", BrowserDownloadURL: "https://example.com/linux.deb"},
		{Name: "pendulum_1.2.0_amd64.rpm", BrowserDownloadURL: "https://example.com/linux.rpm"},
	}

	mac := SelectAssets("darwin", "/Applications/Pendulum.app/Contents/MacOS/pendulum", assets)
	if mac.DownloadURL != "https://example.com/mac.dmg" || mac.ChecksumsURL != "https://example.com/checksums.txt" {
		t.Fatalf("unexpected darwin selection: %+v", mac)
	}

	winDir := t.TempDir()
	winExe := filepath.Join(winDir, "pendulum-desktop.exe")
	winPortable := SelectAssets("windows", winExe, assets)
	if winPortable.DownloadURL != "https://example.com/win-portable.zip" {
		t.Fatalf("expected portable zip without uninstall.exe, got: %+v", winPortable)
	}

	if err := os.WriteFile(filepath.Join(winDir, "uninstall.exe"), []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile uninstall.exe: %v", err)
	}
	winNSIS := SelectAssets("windows", winExe, assets)
	if winNSIS.DownloadURL != "https://example.com/win-setup.exe" {
		t.Fatalf("expected installer exe with uninstall.exe, got: %+v", winNSIS)
	}

	linux := SelectAssets("linux", "/usr/bin/pendulum-desktop", assets)
	if linux.DownloadURL != "https://example.com/linux.deb" && linux.DownloadURL != "https://example.com/linux.rpm" {
		t.Fatalf("unexpected linux selection: %+v", linux)
	}
}

func TestDownloadFileReportsProgress(t *testing.T) {
	body := strings.Repeat("A", 300*1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "file.bin")
	var lastDownloaded, lastTotal int64
	calls := 0
	if err := DownloadFile(context.Background(), srv.Client(), srv.URL, dest, "Pendulum/test", func(d, total int64) {
		calls++
		lastDownloaded = d
		lastTotal = total
	}); err != nil {
		t.Fatalf("DownloadFile: %v", err)
	}
	if calls == 0 || lastDownloaded != int64(len(body)) || lastTotal != int64(len(body)) {
		t.Fatalf("unexpected progress: calls=%d downloaded=%d total=%d", calls, lastDownloaded, lastTotal)
	}
}

func TestAppBundleFromExe(t *testing.T) {
	want := filepath.FromSlash("/Applications/Pendulum.app")
	if got, ok := appBundleFromExe(filepath.FromSlash("/Applications/Pendulum.app/Contents/MacOS/pendulum")); !ok || got != want {
		t.Fatalf("expected %q, got %q (ok=%v)", want, got, ok)
	}
	if _, ok := appBundleFromExe(filepath.FromSlash("/tmp/pendulum.dev.app/Contents/MacOS/pendulum")); ok {
		t.Fatal("expected .dev.app to be rejected")
	}
	if _, ok := appBundleFromExe(filepath.FromSlash("/usr/local/bin/pendulum-desktop")); ok {
		t.Fatal("expected bare binary to be rejected")
	}
}
