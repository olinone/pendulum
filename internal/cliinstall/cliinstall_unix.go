//go:build !windows

package cliinstall

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func defaultLinkPath() string {
	if runtime.GOOS == "darwin" {
		return "/usr/local/bin/pendulum"
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".local", "bin", "pendulum")
	}
	return "/usr/local/bin/pendulum"
}

func GetStatus() Status {
	exe, err := os.Executable()
	if err != nil {
		return Status{Message: fmt.Sprintf("Could not locate app executable: %v", err)}
	}
	return StatusFor(exe, defaultLinkPath())
}

func StatusFor(exePath, linkPath string) Status {
	if runtime.GOOS == "linux" {
		const sysCLI = "/usr/bin/pendulum"
		if info, err := os.Lstat(sysCLI); err == nil && !info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			return Status{
				Installed:   true,
				CanInstall:  false,
				ManagedByOS: true,
				SourcePath:  sysCLI,
				InstallPath: sysCLI,
				Message:     "Installed via system package (/usr/bin/pendulum).",
			}
		}
	}

	src, ok := FindBundledCLI(exePath)
	if !ok {
		return Status{
			Installed:   false,
			CanInstall:  false,
			InstallPath: linkPath,
			Message:     "Bundled CLI not found.",
		}
	}

	srcInfo, srcErr := os.Stat(src)
	if target, err := os.Readlink(linkPath); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(linkPath), target)
		}
		if dstInfo, err := os.Stat(target); err == nil && srcErr == nil && os.SameFile(srcInfo, dstInfo) {
			return Status{
				Installed:   true,
				CanInstall:  true,
				SourcePath:  src,
				InstallPath: linkPath,
				Message:     "Installed at " + linkPath,
			}
		}
	}

	return Status{
		Installed:   false,
		CanInstall:  true,
		SourcePath:  src,
		InstallPath: linkPath,
		Message:     "Not installed on PATH.",
	}
}

func Install() (Status, error) {
	exe, err := os.Executable()
	if err != nil {
		return Status{}, err
	}
	src, ok := FindBundledCLI(exe)
	if !ok {
		return GetStatus(), errors.New("bundled CLI binary not found")
	}
	linkPath := defaultLinkPath()
	if err := InstallTo(src, linkPath); err != nil {
		return StatusFor(exe, linkPath), err
	}
	return StatusFor(exe, linkPath), nil
}

func InstallTo(src, linkPath string) error {
	if strings.TrimSpace(src) == "" {
		return errors.New("source CLI path is required")
	}
	dir := filepath.Dir(linkPath)
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		if info, lerr := os.Lstat(linkPath); lerr == nil {
			if info.Mode()&os.ModeSymlink == 0 {
				return fmt.Errorf("refusing to overwrite non-symlink file at %s", linkPath)
			}
			err = os.Remove(linkPath)
		}
		if err == nil {
			err = os.Symlink(src, linkPath)
		}
	}

	if err != nil && os.IsPermission(err) && runtime.GOOS == "darwin" {
		cmdStr := fmt.Sprintf("mkdir -p %s && ln -sf %s %s", shellQuote(dir), shellQuote(src), shellQuote(linkPath))
		return runMacAdminShell(cmdStr)
	}
	return err
}

func Uninstall() (Status, error) {
	exe, err := os.Executable()
	if err != nil {
		return Status{}, err
	}
	linkPath := defaultLinkPath()
	if err := UninstallFrom(linkPath); err != nil {
		return StatusFor(exe, linkPath), err
	}
	return StatusFor(exe, linkPath), nil
}

func UninstallFrom(linkPath string) error {
	info, err := os.Lstat(linkPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("refusing to remove non-symlink file at %s", linkPath)
	}
	err = os.Remove(linkPath)
	if err != nil && os.IsPermission(err) && runtime.GOOS == "darwin" {
		return runMacAdminShell("rm -f " + shellQuote(linkPath))
	}
	return err
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func runMacAdminShell(shellCmd string) error {
	escaped := strings.ReplaceAll(shellCmd, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	script := fmt.Sprintf(`do shell script "%s" with administrator privileges`, escaped)
	cmd := exec.Command("osascript", "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("administrator command failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return nil
}
