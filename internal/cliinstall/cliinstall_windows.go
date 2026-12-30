//go:build windows

package cliinstall

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	wmSettingChange  = 0x001A
	smtoAbortIfHung  = 0x0002
	envKeyUser       = `Environment`
	envKeySystem     = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`
	pathValueName    = `Path`
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procSendMessageTimeout = user32.NewProc("SendMessageTimeoutW")
)

func GetStatus() Status {
	exe, err := os.Executable()
	if err != nil {
		return Status{Message: fmt.Sprintf("Could not locate app executable: %v", err)}
	}
	src, ok := FindBundledCLI(exe)
	if !ok {
		return Status{
			Installed:  false,
			CanInstall: false,
			Message:    "Bundled CLI not found.",
		}
	}
	dir := filepath.Dir(src)

	if userPath, err := readRegPath(registry.CURRENT_USER, envKeyUser); err == nil {
		if pathListContains(userPath, dir, ';', true) {
			return Status{
				Installed:   true,
				CanInstall:  true,
				SourcePath:  src,
				InstallPath: dir,
				Message:     "Added to user PATH (" + dir + ").",
			}
		}
	}

	if sysPath, err := readRegPath(registry.LOCAL_MACHINE, envKeySystem); err == nil {
		if pathListContains(sysPath, dir, ';', true) {
			return Status{
				Installed:   true,
				CanInstall:  false,
				ManagedByOS: true,
				SourcePath:  src,
				InstallPath: dir,
				Message:     "Installed on system PATH (" + dir + ").",
			}
		}
	}

	return Status{
		Installed:   false,
		CanInstall:  true,
		SourcePath:  src,
		InstallPath: dir,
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
	dir := filepath.Dir(src)

	k, err := registry.OpenKey(registry.CURRENT_USER, envKeyUser, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return GetStatus(), fmt.Errorf("open HKCU\\Environment: %w", err)
	}
	defer k.Close()

	current, _, err := k.GetStringValue(pathValueName)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return GetStatus(), fmt.Errorf("read user PATH: %w", err)
	}
	updated := addDirToPath(current, dir, ';', true)
	if updated != current {
		if err := k.SetExpandStringValue(pathValueName, updated); err != nil {
			return GetStatus(), fmt.Errorf("write user PATH: %w", err)
		}
		broadcastEnvChange()
	}
	return GetStatus(), nil
}

func Uninstall() (Status, error) {
	exe, err := os.Executable()
	if err != nil {
		return Status{}, err
	}
	src, ok := FindBundledCLI(exe)
	if !ok {
		return GetStatus(), nil
	}
	dir := filepath.Dir(src)

	k, err := registry.OpenKey(registry.CURRENT_USER, envKeyUser, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return GetStatus(), fmt.Errorf("open HKCU\\Environment: %w", err)
	}
	defer k.Close()

	current, _, err := k.GetStringValue(pathValueName)
	if errors.Is(err, registry.ErrNotExist) {
		return GetStatus(), nil
	}
	if err != nil {
		return GetStatus(), fmt.Errorf("read user PATH: %w", err)
	}
	updated := removeDirFromPath(current, dir, ';', true)
	if updated != current {
		if err := k.SetExpandStringValue(pathValueName, updated); err != nil {
			return GetStatus(), fmt.Errorf("write user PATH: %w", err)
		}
		broadcastEnvChange()
	}
	return GetStatus(), nil
}

func readRegPath(root registry.Key, keyPath string) (string, error) {
	k, err := registry.OpenKey(root, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	val, _, err := k.GetStringValue(pathValueName)
	return val, err
}

func broadcastEnvChange() {
	envPtr, err := syscall.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	var result uintptr
	_, _, _ = procSendMessageTimeout.Call(
		0xFFFF, // HWND_BROADCAST
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envPtr)),
		smtoAbortIfHung,
		5000,
		uintptr(unsafe.Pointer(&result)),
	)
}
