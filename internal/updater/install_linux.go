//go:build linux

package updater

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func canSelfUpdate(_ string) (bool, string) {
	if _, err := exec.LookPath("pkexec"); err != nil {
		return false, "Self-update on Linux requires pkexec; download the package from GitHub Releases."
	}
	if _, err := exec.LookPath("dpkg"); err == nil {
		return true, ""
	}
	if _, err := exec.LookPath("rpm"); err == nil {
		return true, ""
	}
	return false, "Self-update on Linux requires dpkg or rpm; download the package from GitHub Releases."
}

func installAndRelaunch(pkgPath, exePath string) error {
	lower := strings.ToLower(pkgPath)
	var cmd *exec.Cmd
	switch {
	case strings.HasSuffix(lower, ".deb"):
		cmd = exec.Command("pkexec", "dpkg", "-i", pkgPath)
	case strings.HasSuffix(lower, ".rpm"):
		cmd = exec.Command("pkexec", "rpm", "-U", pkgPath)
	default:
		return fmt.Errorf("unsupported Linux update package: %s", filepath.Base(pkgPath))
	}

	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("install package: %s (%w)", strings.TrimSpace(string(out)), err)
	}

	relaunch := exec.Command(exePath)
	relaunch.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := relaunch.Start(); err != nil {
		return fmt.Errorf("relaunch Pendulum: %w", err)
	}
	return nil
}
