package workerd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWorkerdExecHelper(t *testing.T) {
	marker := os.Getenv("FRPP_TEST_EXEC_MARKER")
	if marker == "" {
		return
	}
	_ = os.WriteFile(marker, []byte("started"), 0644)
	time.Sleep(10 * time.Second)
}

func TestExecManagerMissingBinaryDoesNotLeakAndWakesOnUpdate(t *testing.T) {
	t.Run("exit cleans up when binary is missing", func(t *testing.T) {
		mgr := NewExecManager("", nil)
		mgr.RunCmd("missing-worker", t.TempDir(), nil)
		time.Sleep(50 * time.Millisecond)

		done := make(chan struct{})
		go func() {
			mgr.ExitCmd("missing-worker")
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("ExitCmd blocked when binary path was missing")
		}
		execMgr := mgr.(*workerExecManager)
		_, stillPresent := execMgr.commands.Load("missing-worker")
		require.False(t, stillPresent)
	})

	t.Run("update binary path wakes waiting worker immediately", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "started.txt")
		t.Setenv("FRPP_TEST_EXEC_MARKER", marker)

		exe, err := os.Executable()
		require.NoError(t, err)

		mgr := NewExecManager("", []string{"-test.run=^TestWorkerdExecHelper$"})
		defer mgr.ExitAllCmd()

		// Start with empty configured path pointing to non-existent directory so it waits.
		mgr.RunCmd("wake-worker", t.TempDir(), nil)
		time.Sleep(50 * time.Millisecond)

		start := time.Now()
		mgr.UpdateBinaryPath(exe)

		require.Eventually(t, func() bool {
			data, err := os.ReadFile(marker)
			return err == nil && string(data) == "started"
		}, 2*time.Second, 25*time.Millisecond)
		// Should wake well before the 3s fallback poll timer.
		require.Less(t, time.Since(start), 2*time.Second)
	})
}
