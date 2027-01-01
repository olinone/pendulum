//go:build windows

package vault

import (
	"os/exec"
	"syscall"
)

// createNoWindow prevents Windows from creating a transient console window
// when a GUI-subsystem binary spawns a console subprocess like git.exe.
const createNoWindow = 0x08000000

func configureCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}
