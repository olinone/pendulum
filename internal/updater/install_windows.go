//go:build windows

package updater

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func canSelfUpdate(exePath string) (bool, string) {
	if !strings.HasSuffix(strings.ToLower(exePath), ".exe") {
		return false, "Self-update is only available in packaged Windows builds."
	}
	return true, ""
}

func installAndRelaunch(pkgPath, exePath string) error {
	stageDir := filepath.Dir(pkgPath)
	installDir := filepath.Dir(exePath)
	pid := os.Getpid()
	lower := strings.ToLower(pkgPath)

	var psBody string
	if strings.HasSuffix(lower, ".exe") {
		psBody = fmt.Sprintf(`Start-Process -FilePath %s -ArgumentList '/S' -Wait`, psQuote(pkgPath))
	} else if strings.HasSuffix(lower, ".zip") {
		extractDir := filepath.Join(stageDir, "extracted")
		if err := extractPortableZip(pkgPath, extractDir); err != nil {
			return fmt.Errorf("extract portable archive: %w", err)
		}
		psBody = fmt.Sprintf(`Copy-Item -Path %s -Destination %s -Force`,
			psQuote(filepath.Join(extractDir, "*")), psQuote(installDir))
	} else {
		return fmt.Errorf("unsupported Windows update package: %s", filepath.Base(pkgPath))
	}

	scriptPath := filepath.Join(stageDir, "apply-update.ps1")
	script := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$procId = %d
for ($i = 0; $i -lt 60; $i++) {
  if (-not (Get-Process -Id $procId -ErrorAction SilentlyContinue)) { break }
  Start-Sleep -Milliseconds 250
}
%s
Start-Process -FilePath %s
Start-Sleep -Milliseconds 500
Remove-Item -Path %s -Recurse -Force -ErrorAction SilentlyContinue
`, pid, psBody, psQuote(exePath), psQuote(stageDir))

	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		return fmt.Errorf("write update helper script: %w", err)
	}

	cmd := exec.Command("powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle", "Hidden",
		"-ExecutionPolicy", "Bypass",
		"-File", scriptPath,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start update helper: %w", err)
	}
	return nil
}

func extractPortableZip(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return err
	}

	for _, f := range r.File {
		base := filepath.Base(f.Name)
		lower := strings.ToLower(base)
		if lower != "pendulum-desktop.exe" && lower != "pendulum.exe" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		outPath := filepath.Join(destDir, base)
		out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
