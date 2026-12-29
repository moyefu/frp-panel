package upgrade

import (
	"errors"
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

func TestTrackerTimeoutAndRetention(t *testing.T) {
	now := time.Unix(1700000000, 0)
	tr := NewTracker()
	tr.now = func() time.Time { return now }

	tr.RecordDispatched("stale", "v0.2.1", "v0.2.2", "")
	tr.RecordDispatched("downloading", "v0.2.1", "v0.2.2", "")
	now = now.Add(2 * time.Minute)
	tr.RecordReport("downloading", Progress{Phase: PhaseDownloading, Percent: 30})

	// At 10m from initial dispatch, "stale" times out while "downloading" (8m since report) stays active.
	now = now.Add(8 * time.Minute)
	stale, ok := tr.Get("stale")
	require.True(t, ok)
	require.Equal(t, PhaseFailed, stale.Phase)
	require.Equal(t, "upgrade timed out without progress update", stale.Error)
	require.Equal(t, int64(1700000600000), stale.FinishedAtMs)

	dl, ok := tr.Get("downloading")
	require.True(t, ok)
	require.Equal(t, PhaseDownloading, dl.Phase)

	// After 2m more, "downloading" also times out.
	now = now.Add(2 * time.Minute)
	dl, ok = tr.Get("downloading")
	require.True(t, ok)
	require.Equal(t, PhaseFailed, dl.Phase)
	require.Equal(t, int64(1700000720000), dl.FinishedAtMs)

	// After 28m more (30m since "stale" timed out), "stale" is removed while "downloading" stays 2m longer.
	now = now.Add(28 * time.Minute)
	_, ok = tr.Get("stale")
	require.False(t, ok)
	_, ok = tr.Get("downloading")
	require.True(t, ok)

	now = now.Add(2 * time.Minute)
	_, ok = tr.Get("downloading")
	require.False(t, ok)

	// An active entry untouched past activeStaleTimeout + terminalRetention expires immediately on read.
	tr.RecordDispatched("ancient", "v0.2.1", "v0.2.2", "")
	now = now.Add(DefaultActiveStaleTimeout + DefaultTerminalRetention)
	_, ok = tr.Get("ancient")
	require.False(t, ok)
}

func TestTrackerVersionConvergence(t *testing.T) {
	now := time.Unix(1700000000, 0)
	tr := NewTracker()
	tr.now = func() time.Time { return now }

	tr.RecordDispatched("d1", "v0.2.1", "v0.2.2", "")
	tr.RecordDispatched("f1", "v0.2.1", "v0.2.2", "")
	tr.RecordReport("f1", Progress{Phase: PhaseFailed, Error: "timeout"})
	tr.RecordDispatched("s1", "v0.2.1", "v0.2.2", "")
	tr.OnAgentReconnected("s1", "v0.2.2")
	tr.RecordDispatched("old", "v0.2.1", "v0.2.3", "")

	// Current version >= target clears dispatched/failed entries, keeps recent succeeded, keeps pending newer target.
	items := tr.GetManyWithVersions([]string{"d1", "f1", "s1", "old"}, map[string]string{
		"d1":  "v0.2.2",
		"f1":  "v0.2.3",
		"s1":  "v0.2.2",
		"old": "v0.2.2",
	})
	require.NotContains(t, items, "d1")
	require.NotContains(t, items, "f1")
	require.Contains(t, items, "s1")
	require.Equal(t, PhaseSucceeded, items["s1"].Phase)
	require.Contains(t, items, "old")
	require.Equal(t, PhaseDispatched, items["old"].Phase)

	// Reconnecting with version >= target clears a stale failed entry.
	tr.RecordDispatched("f2", "v0.2.1", "v0.2.2", "")
	tr.RecordReport("f2", Progress{Phase: PhaseFailed, Error: "old failure"})
	tr.OnAgentReconnected("f2", "v0.2.2")
	_, ok := tr.Get("f2")
	require.False(t, ok)

	// Reconnecting with version >= target when still active converges to succeeded.
	tr.RecordDispatched("a3", "v0.2.1", "v0.2.2", "")
	tr.OnAgentReconnected("a3", "v0.2.3")
	a3, ok := tr.Get("a3")
	require.True(t, ok)
	require.Equal(t, PhaseSucceeded, a3.Phase)
	require.Equal(t, "v0.2.3", a3.CurrentVersion)
}

func TestTrackerInstallLifecycleTimeoutAndRetention(t *testing.T) {
	now := time.Unix(1700000000, 0)
	tr := NewTracker()
	tr.now = func() time.Time { return now }

	tr.RecordInstallDispatched("a1", ComponentWorkerd, "https://example.com/workerd.gz")
	p, ok := tr.GetInstall("a1", ComponentWorkerd)
	require.True(t, ok)
	require.Equal(t, InstallPhaseDispatched, p.Phase)
	require.True(t, p.IsActive())

	now = now.Add(2 * time.Second)
	tr.RecordInstallReport("a1", InstallProgress{
		Component:        ComponentWorkerd,
		Phase:            InstallPhaseDownloading,
		DownloadedBytes:  512,
		TotalBytes:       1024,
		SpeedBytesPerSec: 256,
		Percent:          50,
	})
	p, ok = tr.GetInstall("a1", ComponentWorkerd)
	require.True(t, ok)
	require.Equal(t, InstallPhaseDownloading, p.Phase)
	require.Equal(t, "https://example.com/workerd.gz", p.DownloadURL)
	require.Equal(t, 50, p.Percent)
	require.Equal(t, int64(1700000000000), p.StartedAtMs)

	now = now.Add(3 * time.Second)
	tr.RecordInstallReport("a1", InstallProgress{
		Component: ComponentWorkerd,
		Phase:     InstallPhaseExtracting,
		Percent:   90,
	})
	p, _ = tr.GetInstall("a1", ComponentWorkerd)
	require.Equal(t, InstallPhaseExtracting, p.Phase)

	now = now.Add(1 * time.Second)
	tr.RecordInstallResult("a1", ComponentWorkerd, "/usr/local/bin/workerd", nil)
	p, _ = tr.GetInstall("a1", ComponentWorkerd)
	require.Equal(t, InstallPhaseSucceeded, p.Phase)
	require.Equal(t, 100, p.Percent)
	require.Equal(t, "/usr/local/bin/workerd", p.ExecutablePath)
	require.False(t, p.IsActive())

	// Failure result records error and clears speed.
	tr.RecordInstallDispatched("a1", ComponentWireGuard, "https://example.com/wg.msi")
	tr.RecordInstallReport("a1", InstallProgress{
		Component:        ComponentWireGuard,
		Phase:            InstallPhaseDownloading,
		SpeedBytesPerSec: 1200,
		Percent:          25,
	})
	tr.RecordInstallResult("a1", ComponentWireGuard, "", errors.New("msiexec failed"))
	wg, ok := tr.GetInstall("a1", ComponentWireGuard)
	require.True(t, ok)
	require.Equal(t, InstallPhaseFailed, wg.Phase)
	require.Equal(t, int64(0), wg.SpeedBytesPerSec)
	require.Equal(t, "msiexec failed", wg.Error)

	many := tr.GetManyInstalls([]string{"a1", "missing"})
	require.Len(t, many, 1)
	require.Contains(t, many["a1"], ComponentWorkerd)
	require.Contains(t, many["a1"], ComponentWireGuard)

	// Stale timeout + retention cleanup.
	tr.RecordInstallDispatched("stale", ComponentWorkerd, "")
	now = now.Add(DefaultActiveStaleTimeout)
	stale, ok := tr.GetInstall("stale", ComponentWorkerd)
	require.True(t, ok)
	require.Equal(t, InstallPhaseFailed, stale.Phase)
	require.Equal(t, "install timed out without progress update", stale.Error)

	now = now.Add(DefaultTerminalRetention)
	_, ok = tr.GetInstall("stale", ComponentWorkerd)
	require.False(t, ok)
}
