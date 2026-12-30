package cliinstall

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPathListHelpers(t *testing.T) {
	initial := `C:\Windows\System32;C:\Tools\`
	if !pathListContains(initial, `c:\tools`, ';', true) {
		t.Fatal("expected case-insensitive trailing-slash match")
	}
	if pathListContains(initial, `C:\Other`, ';', true) {
		t.Fatal("did not expect C:\\Other to match")
	}

	// Adding an existing entry is a no-op.
	if got := addDirToPath(initial, `c:\tools`, ';', true); got != initial {
		t.Fatalf("expected no-op add, got %q", got)
	}

	added := addDirToPath(initial, `C:\Pendulum`, ';', true)
	if !pathListContains(added, `C:\Pendulum`, ';', true) {
		t.Fatalf("expected added dir in %q", added)
	}

	removed := removeDirFromPath(added, `c:\pendulum\`, ';', true)
	if pathListContains(removed, `C:\Pendulum`, ';', true) {
		t.Fatalf("expected dir removed from %q", removed)
	}

	if got := addDirToPath("", "/usr/local/bin", ':', false); got != "/usr/local/bin" {
		t.Fatalf("expected single entry for empty path, got %q", got)
	}
}

func TestFindBundledCLI(t *testing.T) {
	root := t.TempDir()
	var exePath, cliPath string
	switch runtime.GOOS {
	case "darwin":
		exePath = filepath.Join(root, "Pendulum.app", "Contents", "MacOS", "pendulum")
		cliPath = filepath.Join(root, "Pendulum.app", "Contents", "Resources", "bin", "pendulum")
	case "windows":
		exePath = filepath.Join(root, "pendulum-desktop.exe")
		cliPath = filepath.Join(root, "pendulum.exe")
	default:
		exePath = filepath.Join(root, "pendulum-desktop")
		cliPath = filepath.Join(root, "pendulum")
	}

	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatalf("mkdir exe dir: %v", err)
	}
	if err := os.WriteFile(exePath, []byte("gui"), 0o755); err != nil {
		t.Fatalf("write exe: %v", err)
	}
	// When CLI matches the executable itself, FindBundledCLI must ignore self.
	if _, ok := FindBundledCLI(exePath); ok {
		t.Fatal("did not expect FindBundledCLI to return executable itself")
	}

	if err := os.MkdirAll(filepath.Dir(cliPath), 0o755); err != nil {
		t.Fatalf("mkdir cli dir: %v", err)
	}
	if err := os.WriteFile(cliPath, []byte("cli"), 0o755); err != nil {
		t.Fatalf("write cli: %v", err)
	}

	got, ok := FindBundledCLI(exePath)
	if !ok {
		t.Fatal("expected bundled CLI to be found")
	}
	wantAbs, _ := filepath.Abs(cliPath)
	if resolved, err := filepath.EvalSymlinks(wantAbs); err == nil {
		wantAbs = resolved
	}
	if got != wantAbs {
		t.Fatalf("FindBundledCLI = %q, want %q", got, wantAbs)
	}
}
