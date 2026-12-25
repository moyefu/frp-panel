package upgrade

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLockHandlesStaleFileAndConcurrency(t *testing.T) {
	workDir := t.TempDir()
	lockPath := filepath.Join(workDir, "upgrade.lock")

	// Simulate a leftover stale lock file from a crashed older version.
	require.NoError(t, os.WriteFile(lockPath, nil, 0o600))

	unlock1, err := lock(workDir)
	require.NoError(t, err, "stale unlocked upgrade.lock must not block acquiring the lock")

	// A second concurrent lock attempt must fail immediately.
	unlock2, err := lock(workDir)
	require.Error(t, err)
	require.Nil(t, unlock2)
	require.Contains(t, err.Error(), "upgrade already in progress")

	// Unlock must be safe to call multiple times and allow re-acquiring.
	unlock1()
	unlock1()

	unlock3, err := lock(workDir)
	require.NoError(t, err)
	unlock3()
}
