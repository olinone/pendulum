//go:build darwin

package updater

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func canSelfUpdate(exePath string) (bool, string) {
	if _, ok := appBundleFromExe(exePath); !ok {
		return false, "Self-update is only available in installed macOS app bundles."
	}
	return true, ""
}

func installAndRelaunch(dmgPath, exePath string) error {
	targetApp, ok := appBundleFromExe(exePath)
	if !ok {
		return errors.New("current executable is not inside an installed .app bundle")
	}

	stageDir := filepath.Dir(dmgPath)
	mountDir := filepath.Join(stageDir, "mnt")
	if err := os.MkdirAll(mountDir, 0o700); err != nil {
		return fmt.Errorf("create mount directory: %w", err)
	}

	attachCmd := exec.Command("hdiutil", "attach", "-nobrowse", "-readonly", "-mountpoint", mountDir, dmgPath)
	if out, err := attachCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("mount disk image: %s (%w)", strings.TrimSpace(string(out)), err)
	}

	detached := false
	detach := func() {
		if !detached {
			_ = exec.Command("hdiutil", "detach", "-force", mountDir).Run()
			detached = true
		}
	}
	defer detach()

	srcApp := filepath.Join(mountDir, filepath.Base(targetApp))
	if _, err := os.Stat(srcApp); err != nil {
		// Fall back to Pendulum.app or the first .app inside the mounted DMG.
		entries, rerr := os.ReadDir(mountDir)
		if rerr != nil {
			return fmt.Errorf("read mounted disk image: %w", rerr)
		}
		found := ""
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".app") {
				found = filepath.Join(mountDir, e.Name())
				break
			}
		}
		if found == "" {
			return errors.New("no .app bundle found inside downloaded disk image")
		}
		srcApp = found
	}

	stagedApp := filepath.Join(stageDir, "Pendulum.app")
	dittoCmd := exec.Command("ditto", srcApp, stagedApp)
	if out, err := dittoCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("extract app bundle: %s (%w)", strings.TrimSpace(string(out)), err)
	}

	detach()
	_ = os.Remove(dmgPath)

	parentDir := filepath.Dir(targetApp)
	needAdmin := !isDirWritable(parentDir)
	pid := os.Getpid()
	scriptPath := filepath.Join(stageDir, "apply-update.sh")
	script := buildUpdateScript(pid, targetApp, stagedApp, stageDir, needAdmin)

	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		return fmt.Errorf("write update helper script: %w", err)
	}

	cmd := exec.Command("/bin/sh", scriptPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start update helper: %w", err)
	}
	return nil
}

func buildUpdateScript(pid int, targetApp, stagedApp, stageDir string, needAdmin bool) string {
	quotedTarget := shellQuote(targetApp)
	quotedStaged := shellQuote(stagedApp)
	quotedStageDir := shellQuote(stageDir)

	var swapBody string
	if needAdmin {
		inner := fmt.Sprintf("rm -rf %s && mv %s %s", quotedTarget, quotedStaged, quotedTarget)
		escaped := strings.ReplaceAll(inner, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `"`, `\"`)
		swapBody = fmt.Sprintf(`/usr/bin/osascript -e 'do shell script "%s" with administrator privileges'`, escaped)
	} else {
		swapBody = fmt.Sprintf("rm -rf %s && mv %s %s", quotedTarget, quotedStaged, quotedTarget)
	}

	// Give LaunchServices a brief moment to finish unregistering the exited process
	// and use `open -n` with retries so macOS launches a fresh instance of the
	// newly replaced bundle rather than attempting to reactivate the old one.
	return fmt.Sprintf(`#!/bin/sh
set -eu
PID=%d
i=0
while kill -0 "$PID" 2>/dev/null && [ "$i" -lt 60 ]; do
  sleep 0.25
  i=$((i + 1))
done
%s
/usr/bin/xattr -dr com.apple.quarantine %s 2>/dev/null || true
/usr/bin/touch %s 2>/dev/null || true
sleep 0.5
attempt=0
while [ "$attempt" -lt 3 ]; do
  if /usr/bin/open -n %s; then
    break
  fi
  attempt=$((attempt + 1))
  sleep 1
done
rm -rf %s
`, pid, swapBody, quotedTarget, quotedTarget, quotedTarget, quotedStageDir)
}

func isDirWritable(dir string) bool {
	probe, err := os.CreateTemp(dir, ".pendulum-write-check-*")
	if err != nil {
		return false
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return true
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
