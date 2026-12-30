//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func testBrokerAddr(t *testing.T) string {
	t.Helper()
	sockDir, err := os.MkdirTemp("/tmp", "pdlm-cli-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	return filepath.Join(sockDir, "b.sock")
}
