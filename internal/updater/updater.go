package updater

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Asset describes a single release artifact from the GitHub Releases API.
type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// Progress reports live self-update status to the UI.
type Progress struct {
	Stage           string `json:"stage"` // "downloading" | "verifying" | "installing" | "restarting"
	BytesDownloaded int64  `json:"bytesDownloaded"`
	TotalBytes      int64  `json:"totalBytes"`
	Percent         int    `json:"percent"`
	Message         string `json:"message"`
}

// SelectedAssets holds the matched platform download and checksums URLs.
type SelectedAssets struct {
	AssetName    string
	DownloadURL  string
	ChecksumsURL string
}

// SelectAssets chooses the best installer/package asset for goos/exePath and locates checksums.txt.
func SelectAssets(goos, exePath string, assets []Asset) SelectedAssets {
	var out SelectedAssets
	for _, a := range assets {
		if strings.EqualFold(a.Name, "checksums.txt") && a.BrowserDownloadURL != "" {
			out.ChecksumsURL = a.BrowserDownloadURL
			break
		}
	}

	switch goos {
	case "darwin":
		for _, a := range assets {
			if strings.HasSuffix(strings.ToLower(a.Name), ".dmg") && a.BrowserDownloadURL != "" {
				out.AssetName = a.Name
				out.DownloadURL = a.BrowserDownloadURL
				return out
			}
		}
	case "windows":
		preferInstaller := false
		if exePath != "" {
			if _, err := os.Stat(filepath.Join(filepath.Dir(exePath), "uninstall.exe")); err == nil {
				preferInstaller = true
			}
		}
		var installer, portable Asset
		for _, a := range assets {
			if a.BrowserDownloadURL == "" {
				continue
			}
			lower := strings.ToLower(a.Name)
			if installer.BrowserDownloadURL == "" && strings.HasSuffix(lower, "-installer.exe") {
				installer = a
			}
			if portable.BrowserDownloadURL == "" && strings.HasSuffix(lower, ".zip") && !strings.Contains(lower, "cli") {
				portable = a
			}
		}
		if preferInstaller {
			if installer.BrowserDownloadURL != "" {
				out.AssetName, out.DownloadURL = installer.Name, installer.BrowserDownloadURL
			} else if portable.BrowserDownloadURL != "" {
				out.AssetName, out.DownloadURL = portable.Name, portable.BrowserDownloadURL
			}
		} else {
			if portable.BrowserDownloadURL != "" {
				out.AssetName, out.DownloadURL = portable.Name, portable.BrowserDownloadURL
			} else if installer.BrowserDownloadURL != "" {
				out.AssetName, out.DownloadURL = installer.Name, installer.BrowserDownloadURL
			}
		}
	case "linux":
		_, dpkgErr := os.Stat("/var/lib/dpkg")
		preferDeb := dpkgErr == nil
		var deb, rpm Asset
		for _, a := range assets {
			if a.BrowserDownloadURL == "" {
				continue
			}
			lower := strings.ToLower(a.Name)
			if deb.BrowserDownloadURL == "" && strings.HasSuffix(lower, ".deb") {
				deb = a
			}
			if rpm.BrowserDownloadURL == "" && strings.HasSuffix(lower, ".rpm") {
				rpm = a
			}
		}
		if preferDeb {
			if deb.BrowserDownloadURL != "" {
				out.AssetName, out.DownloadURL = deb.Name, deb.BrowserDownloadURL
			} else if rpm.BrowserDownloadURL != "" {
				out.AssetName, out.DownloadURL = rpm.Name, rpm.BrowserDownloadURL
			}
		} else {
			if rpm.BrowserDownloadURL != "" {
				out.AssetName, out.DownloadURL = rpm.Name, rpm.BrowserDownloadURL
			} else if deb.BrowserDownloadURL != "" {
				out.AssetName, out.DownloadURL = deb.Name, deb.BrowserDownloadURL
			}
		}
	}
	return out
}

// ParseChecksums parses sha256sum output ("<hex>  <filename>" or "<hex> *<filename>").
func ParseChecksums(r io.Reader) map[string]string {
	out := make(map[string]string)
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		if len(sum) != 64 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		base := filepath.Base(name)
		out[base] = sum
	}
	return out
}

// VerifySHA256 verifies that filePath matches expectedHex (case-insensitive).
func VerifySHA256(filePath, expectedHex string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	want := strings.ToLower(strings.TrimSpace(expectedHex))
	if got != want {
		return fmt.Errorf("SHA-256 checksum mismatch: got %s, want %s", got, want)
	}
	return nil
}

// DownloadFile streams url into destPath while reporting progress periodically.
func DownloadFile(ctx context.Context, client *http.Client, url, destPath, userAgent string, onProgress func(downloaded, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()

	total := resp.ContentLength
	var downloaded int64
	var lastReportedBytes int64
	lastPercent := -1

	buf := make([]byte, 32*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			downloaded += int64(n)
			if onProgress != nil {
				pct := -1
				if total > 0 {
					pct = int((downloaded * 100) / total)
				}
				if downloaded-lastReportedBytes >= 128*1024 || (pct >= 0 && pct != lastPercent) {
					onProgress(downloaded, total)
					lastReportedBytes = downloaded
					lastPercent = pct
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}

	if err := f.Close(); err != nil {
		return err
	}
	if onProgress != nil {
		onProgress(downloaded, total)
	}
	return nil
}

// CanSelfUpdate reports whether the currently running binary supports in-place self-updating.
func CanSelfUpdate() (bool, string) {
	exe, err := os.Executable()
	if err != nil {
		return false, "Could not locate current executable."
	}
	return canSelfUpdate(exe)
}

// Apply downloads, verifies SHA-256 against checksums.txt, stages, and triggers install & relaunch.
func Apply(ctx context.Context, client *http.Client, userAgent string, assets SelectedAssets, onProgress func(Progress)) error {
	emit := func(p Progress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	ok, reason := CanSelfUpdate()
	if !ok {
		return errors.New(reason)
	}
	if assets.DownloadURL == "" || assets.AssetName == "" {
		return errors.New("no compatible update package found for this platform")
	}
	if assets.ChecksumsURL == "" {
		return errors.New("release is missing checksums.txt for verification")
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate current executable: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "pendulum-update-*")
	if err != nil {
		return fmt.Errorf("create temp directory: %w", err)
	}

	checksumsPath := filepath.Join(tmpDir, "checksums.txt")
	emit(Progress{Stage: "downloading", Percent: 0, Message: "Fetching checksums…"})
	if err := DownloadFile(ctx, client, assets.ChecksumsURL, checksumsPath, userAgent, nil); err != nil {
		_ = os.RemoveAll(tmpDir)
		return fmt.Errorf("download checksums: %w", err)
	}

	cf, err := os.Open(checksumsPath)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return fmt.Errorf("read checksums: %w", err)
	}
	sums := ParseChecksums(cf)
	_ = cf.Close()

	expectedSum, found := sums[filepath.Base(assets.AssetName)]
	if !found {
		_ = os.RemoveAll(tmpDir)
		return fmt.Errorf("checksum entry missing for %s", assets.AssetName)
	}

	pkgPath := filepath.Join(tmpDir, filepath.Base(assets.AssetName))
	emit(Progress{Stage: "downloading", Percent: 0, Message: "Downloading " + assets.AssetName + "…"})
	if err := DownloadFile(ctx, client, assets.DownloadURL, pkgPath, userAgent, func(downloaded, total int64) {
		pct := 0
		msg := fmt.Sprintf("Downloading… %.1f MB", float64(downloaded)/(1024*1024))
		if total > 0 {
			pct = int((downloaded * 100) / total)
			msg = fmt.Sprintf("Downloading… %.1f / %.1f MB (%d%%)",
				float64(downloaded)/(1024*1024), float64(total)/(1024*1024), pct)
		}
		emit(Progress{
			Stage:           "downloading",
			BytesDownloaded: downloaded,
			TotalBytes:      total,
			Percent:         pct,
			Message:         msg,
		})
	}); err != nil {
		_ = os.RemoveAll(tmpDir)
		return fmt.Errorf("download update: %w", err)
	}

	emit(Progress{Stage: "verifying", Percent: 100, Message: "Verifying SHA-256 checksum…"})
	if err := VerifySHA256(pkgPath, expectedSum); err != nil {
		_ = os.RemoveAll(tmpDir)
		return err
	}

	emit(Progress{Stage: "installing", Percent: 100, Message: "Installing update…"})
	if err := installAndRelaunch(pkgPath, exe); err != nil {
		_ = os.RemoveAll(tmpDir)
		return err
	}

	emit(Progress{Stage: "restarting", Percent: 100, Message: "Restarting Pendulum…"})
	return nil
}

// appBundleFromExe returns the enclosing .app bundle path when exePath is inside a
// non-development macOS application bundle (<Bundle>.app/Contents/MacOS/<bin>).
func appBundleFromExe(exePath string) (string, bool) {
	cleaned := filepath.Clean(exePath)
	macosDir := filepath.Dir(cleaned)
	if filepath.Base(macosDir) != "MacOS" {
		return "", false
	}
	contentsDir := filepath.Dir(macosDir)
	if filepath.Base(contentsDir) != "Contents" {
		return "", false
	}
	bundleDir := filepath.Dir(contentsDir)
	if !strings.HasSuffix(bundleDir, ".app") || strings.HasSuffix(bundleDir, ".dev.app") {
		return "", false
	}
	return bundleDir, true
}
