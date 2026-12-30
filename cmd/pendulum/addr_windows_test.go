//go:build windows

package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func testBrokerAddr(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf(`\\.\pipe\pendulum-cli-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
}
