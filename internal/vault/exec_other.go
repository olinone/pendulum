//go:build !windows

package vault

import "os/exec"

func configureCommand(_ *exec.Cmd) {}
