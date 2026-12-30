//go:build windows

package broker

import (
	"fmt"
	"net"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

const defaultDialTimeout = 5 * time.Second

func currentUserSID() (string, error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("get current user SID: %w", err)
	}
	return tu.User.Sid.String(), nil
}

// DefaultAddress returns the per-user Windows named pipe path for the broker.
func DefaultAddress() (string, error) {
	sid, err := currentUserSID()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`\\.\pipe\pendulum-broker-%s`, sid), nil
}

// Listen creates a Windows named pipe listener restricted to the current user ACL.
func Listen(addr string) (net.Listener, error) {
	if addr == "" {
		var err error
		addr, err = DefaultAddress()
		if err != nil {
			return nil, err
		}
	}
	sid, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	// Protected DACL granting Generic All exclusively to the current user SID.
	sddl := fmt.Sprintf("D:P(A;;GA;;;%s)", sid)
	ln, err := winio.ListenPipe(addr, &winio.PipeConfig{
		SecurityDescriptor: sddl,
		InputBufferSize:    65536,
		OutputBufferSize:   65536,
	})
	if err != nil {
		return nil, fmt.Errorf("listen pipe %s: %w", addr, err)
	}
	return ln, nil
}

// Dial connects to the local Windows named pipe broker.
func Dial(addr string) (net.Conn, error) {
	if addr == "" {
		var err error
		addr, err = DefaultAddress()
		if err != nil {
			return nil, err
		}
	}
	timeout := defaultDialTimeout
	return winio.DialPipe(addr, &timeout)
}
