//go:build !windows

package broker

import (
	"os"
	"path/filepath"
	"testing"
)

func testBrokerAddr(t *testing.T) string {
	t.Helper()
	// Use a short /tmp path because macOS sun_path is limited to 104 bytes.
	sockDir, err := os.MkdirTemp("/tmp", "pdlm-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	return filepath.Join(sockDir, "b.sock")
}
