//go:build !windows

package cliinstall

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestUnixInstallStatusAndUninstall(t *testing.T) {
	if runtime.GOOS == "linux" {
		if _, err := os.Lstat("/usr/bin/pendulum"); err == nil {
			t.Skip("system /usr/bin/pendulum present on host")
		}
	}

	root := t.TempDir()
	var exePath, cliPath string
	if runtime.GOOS == "darwin" {
		exePath = filepath.Join(root, "Pendulum.app", "Contents", "MacOS", "pendulum")
		cliPath = filepath.Join(root, "Pendulum.app", "Contents", "Resources", "bin", "pendulum")
	} else {
		exePath = filepath.Join(root, "pendulum-desktop")
		cliPath = filepath.Join(root, "pendulum")
	}
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(cliPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exePath, []byte("gui"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cliPath, []byte("cli"), 0o755); err != nil {
		t.Fatal(err)
	}

	linkPath := filepath.Join(root, "bin", "pendulum")

	st := StatusFor(exePath, linkPath)
	if st.Installed || !st.CanInstall {
		t.Fatalf("expected uninstalled & installable status, got %+v", st)
	}

	if err := InstallTo(cliPath, linkPath); err != nil {
		t.Fatalf("InstallTo: %v", err)
	}
	st = StatusFor(exePath, linkPath)
	if !st.Installed || !st.CanInstall {
		t.Fatalf("expected installed status after InstallTo, got %+v", st)
	}

	if err := UninstallFrom(linkPath); err != nil {
		t.Fatalf("UninstallFrom: %v", err)
	}
	st = StatusFor(exePath, linkPath)
	if st.Installed {
		t.Fatalf("expected uninstalled status after UninstallFrom, got %+v", st)
	}

	// Uninstall on missing path is idempotent.
	if err := UninstallFrom(linkPath); err != nil {
		t.Fatalf("idempotent UninstallFrom: %v", err)
	}

	// Refuse to overwrite or delete non-symlink files.
	if err := os.WriteFile(linkPath, []byte("real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := InstallTo(cliPath, linkPath); err == nil {
		t.Fatal("expected InstallTo to refuse overwriting non-symlink file")
	}
	if err := UninstallFrom(linkPath); err == nil {
		t.Fatal("expected UninstallFrom to refuse deleting non-symlink file")
	}
}
