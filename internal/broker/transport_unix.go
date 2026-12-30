//go:build !windows

package broker

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
)

// DefaultAddress returns the per-user Unix domain socket path for the broker.
func DefaultAddress() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	socketDir := filepath.Join(dir, "pendulum")
	if err := os.MkdirAll(socketDir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(socketDir, "broker.sock"), nil
}

// Listen creates a local Unix domain socket with 0600 permissions.
func Listen(addr string) (net.Listener, error) {
	if addr == "" {
		var err error
		addr, err = DefaultAddress()
		if err != nil {
			return nil, err
		}
	}
	_ = os.Remove(addr)
	ln, err := net.Listen("unix", addr)
	if err != nil {
		return nil, fmt.Errorf("listen unix %s: %w", addr, err)
	}
	if err := os.Chmod(addr, 0o600); err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("chmod socket %s: %w", addr, err)
	}
	return ln, nil
}

// Dial connects to the local Unix domain socket broker.
func Dial(addr string) (net.Conn, error) {
	if addr == "" {
		var err error
		addr, err = DefaultAddress()
		if err != nil {
			return nil, err
		}
	}
	return net.Dial("unix", addr)
}
