//go:build windows

package broker

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func testBrokerAddr(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf(`\\.\pipe\pendulum-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
}
