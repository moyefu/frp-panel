//go:build !windows

package upgrade

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func stopProcessGracefully(pid int, waitTimeout time.Duration) error {
	if pid <= 1 || pid == os.Getpid() {
		return fmt.Errorf("refusing to stop invalid pid %d", pid)
	}
	if !isProcessAlive(pid) {
		return nil
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("send SIGTERM to pid %d: %w", pid, err)
	}
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if !isProcessAlive(pid) {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("send SIGKILL to pid %d: %w", pid, err)
	}
	killDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(killDeadline) {
		if !isProcessAlive(pid) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	if isProcessAlive(pid) {
		return fmt.Errorf("process %d did not exit after SIGKILL", pid)
	}
	return nil
}
