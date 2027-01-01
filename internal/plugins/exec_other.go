//go:build !windows

package plugins

import "os/exec"

func configureCommand(_ *exec.Cmd) {}
