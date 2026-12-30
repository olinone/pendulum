package cliinstall

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Status struct {
	Installed   bool   `json:"installed"`
	CanInstall  bool   `json:"canInstall"`
	ManagedByOS bool   `json:"managedByOs,omitempty"`
	SourcePath  string `json:"sourcePath,omitempty"`
	InstallPath string `json:"installPath,omitempty"`
	Message     string `json:"message"`
}

func FindBundledCLI(exePath string) (string, bool) {
	if exePath == "" {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(exePath)
	if err == nil {
		exePath = resolved
	}
	exeInfo, exeErr := os.Stat(exePath)
	exeDir := filepath.Dir(exePath)

	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			filepath.Join(exeDir, "..", "Resources", "bin", "pendulum"),
			filepath.Join(exeDir, "pendulum"),
		}
	case "windows":
		candidates = []string{
			filepath.Join(exeDir, "pendulum.exe"),
		}
	default:
		candidates = []string{
			filepath.Join(exeDir, "pendulum"),
			"/usr/bin/pendulum",
		}
	}

	for _, cand := range candidates {
		abs, err := filepath.Abs(cand)
		if err != nil {
			continue
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			continue
		}
		if exeErr == nil && os.SameFile(exeInfo, info) {
			continue
		}
		return abs, true
	}
	return "", false
}

func normalizeDir(dir string, caseInsensitive bool) string {
	cleaned := strings.TrimRight(strings.TrimSpace(dir), `/\`)
	if caseInsensitive {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func pathListContains(pathVal, dir string, sep byte, caseInsensitive bool) bool {
	target := normalizeDir(dir, caseInsensitive)
	if target == "" {
		return false
	}
	for _, entry := range strings.Split(pathVal, string(sep)) {
		if normalizeDir(entry, caseInsensitive) == target {
			return true
		}
	}
	return false
}

func addDirToPath(pathVal, dir string, sep byte, caseInsensitive bool) string {
	dir = strings.TrimSpace(dir)
	if dir == "" || pathListContains(pathVal, dir, sep, caseInsensitive) {
		return pathVal
	}
	trimmed := strings.TrimRight(pathVal, string(sep))
	if trimmed == "" {
		return dir
	}
	return trimmed + string(sep) + dir
}

func removeDirFromPath(pathVal, dir string, sep byte, caseInsensitive bool) string {
	target := normalizeDir(dir, caseInsensitive)
	if target == "" {
		return pathVal
	}
	var kept []string
	for _, entry := range strings.Split(pathVal, string(sep)) {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		if normalizeDir(entry, caseInsensitive) == target {
			continue
		}
		kept = append(kept, entry)
	}
	return strings.Join(kept, string(sep))
}
