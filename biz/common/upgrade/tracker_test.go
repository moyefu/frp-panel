package upgrade

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTrackerLifecycle(t *testing.T) {
	now := time.Unix(1700000000, 0)
	tr := NewTracker()
	tr.now = func() time.Time { return now }

	tr.RecordDispatched("a1", "v0.2.0", "v0.2.1", "https://example.com/frpp")
	p, ok := tr.Get("a1")
	require.True(t, ok)
	require.Equal(t, PhaseDispatched, p.Phase)
	require.Equal(t, "v0.2.0", p.PreviousVersion)
	require.True(t, p.IsActive())

	now = now.Add(2 * time.Second)
	tr.RecordReport("a1", Progress{
		Phase:            PhaseDownloading,
		DownloadedBytes:  50,
		TotalBytes:       100,
		SpeedBytesPerSec: 25,
		Percent:          50,
	})
	p, ok = tr.Get("a1")
	require.True(t, ok)
	require.Equal(t, PhaseDownloading, p.Phase)
	require.Equal(t, "v0.2.0", p.PreviousVersion)
	require.Equal(t, 50, p.Percent)
	require.Equal(t, int64(1700000000000), p.StartedAtMs)
	require.Equal(t, int64(1700000002000), p.UpdatedAtMs)

	// Reconnect before restarting and without version change keeps downloading state.
	tr.OnAgentReconnected("a1", "v0.2.0")
	p, _ = tr.Get("a1")
	require.Equal(t, PhaseDownloading, p.Phase)

	// Reconnect while restarting converges to succeeded.
	now = now.Add(5 * time.Second)
	tr.RecordReport("a1", Progress{Phase: PhaseRestarting, Percent: 100})
	tr.OnAgentReconnected("a1", "v0.2.1")
	p, _ = tr.Get("a1")
	require.Equal(t, PhaseSucceeded, p.Phase)
	require.Equal(t, "v0.2.1", p.CurrentVersion)
	require.Equal(t, 100, p.Percent)
	require.False(t, p.IsActive())
	require.Equal(t, now.UnixMilli(), p.FinishedAtMs)

	// Version change while still active also converges to succeeded.
	tr.RecordDispatched("a2", "v0.2.0", "v0.2.1", "")
	tr.OnAgentReconnected("a2", "v0.2.1")
	p2, _ := tr.Get("a2")
	require.Equal(t, PhaseSucceeded, p2.Phase)
	require.Equal(t, "v0.2.1", p2.CurrentVersion)

	many := tr.GetMany([]string{"a1", "a2", "missing"})
	require.Len(t, many, 2)
	require.Contains(t, many, "a1")
	require.Contains(t, many, "a2")
}
