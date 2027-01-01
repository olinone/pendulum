//go:build darwin

package updater

import (
	"os/exec"
	"strings"
	"testing"
)

func TestBuildUpdateScript(t *testing.T) {
	t.Run("user writable swap", func(t *testing.T) {
		script := buildUpdateScript(4242, "/Applications/Pendulum.app", "/tmp/stage/Pendulum.app", "/tmp/stage", false)

		if !strings.Contains(script, "PID=4242") {
			t.Fatalf("expected PID wait in script:\n%s", script)
		}
		if strings.Contains(script, "osascript") {
			t.Fatalf("did not expect osascript for writable dir:\n%s", script)
		}
		if !strings.Contains(script, "/usr/bin/open -n '/Applications/Pendulum.app'") {
			t.Fatalf("expected /usr/bin/open -n relaunch in script:\n%s", script)
		}
		if strings.Contains(script, "open -a") {
			t.Fatalf("did not expect open -a in script:\n%s", script)
		}

		cmd := exec.Command("/bin/sh", "-n")
		cmd.Stdin = strings.NewReader(script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("script failed sh -n syntax check: %s (%v)", string(out), err)
		}
	})

	t.Run("admin swap with spaces and quotes", func(t *testing.T) {
		script := buildUpdateScript(99, "/Applications/My Pendulum's.app", "/tmp/stage/Pendulum.app", "/tmp/stage", true)

		if !strings.Contains(script, "/usr/bin/osascript") {
			t.Fatalf("expected osascript for admin swap:\n%s", script)
		}
		if !strings.Contains(script, "/usr/bin/open -n '/Applications/My Pendulum'\\''s.app'") {
			t.Fatalf("expected properly shell-quoted target in open -n:\n%s", script)
		}

		cmd := exec.Command("/bin/sh", "-n")
		cmd.Stdin = strings.NewReader(script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("script failed sh -n syntax check: %s (%v)", string(out), err)
		}
	})
}
