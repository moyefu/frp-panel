package agent

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/frpc"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/fatedier/frp/client/proxy"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/stretchr/testify/require"
)

type fakeWatchdogClientSvc struct {
	app.FRPClientService
	mu       sync.Mutex
	statuses map[string]*proxy.WorkingStatus
}

func (f *fakeWatchdogClientSvc) Run(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (f *fakeWatchdogClientSvc) GetProxyStatus(name string) (*proxy.WorkingStatus, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.statuses[name]
	return st, ok
}

func (f *fakeWatchdogClientSvc) setStatus(name, phase, errMsg string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.statuses == nil {
		f.statuses = make(map[string]*proxy.WorkingStatus)
	}
	f.statuses[name] = &proxy.WorkingStatus{Name: name, Type: "tcp", Phase: phase, Err: errMsg}
}

func setupWatchdogTestClient(t *testing.T, id string, svc *fakeWatchdogClientSvc, desired pb.FRPDesiredState, applyErr string) app.FRPClientManager {
	t.Helper()
	ctrl := frpc.NewFRPClientManager()
	t.Cleanup(ctrl.DeleteAll)
	common, proxies, visitors, err := utils.LoadClientConfigWithOptions(
		[]byte(`{"serverAddr":"127.0.0.1","serverPort":1,"proxies":[{"name":"web","type":"tcp","localPort":8080,"remotePort":9090}]}`),
		true,
		applyManagedClientResilienceDefaults,
	)
	require.NoError(t, err)
	err = ctrl.WithClientLock(id, func(i app.FRPClientInstance) error {
		i.RuntimeInfo().AttemptedVersion = 1
		i.RuntimeInfo().AppliedVersion = 1
		i.RuntimeInfo().DesiredState = desired
		i.RuntimeInfo().ApplyError = applyErr
		i.SetCurrentConfig(&defs.FRPClientConfig{Common: common, Proxies: proxies, Visitors: visitors})
		if svc != nil {
			i.Add(svc)
			i.Run(context.Background())
		}
		return nil
	})
	require.NoError(t, err)
	return ctrl
}

func TestFRPCWatchdog_ThresholdBackoffAndRecovery(t *testing.T) {
	svc := &fakeWatchdogClientSvc{}
	svc.setStatus("web", proxy.ProxyPhaseStartErr, "connection refused")
	ctrl := setupWatchdogTestClient(t, "c1", svc, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, "")

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	w := newFRPCWatchdog()
	w.now = func() time.Time { return now }

	reports := 0
	requestReport := func() { reports++ }

	// First observation starts timer, no restart yet.
	w.inspect(context.Background(), ctrl, nil, requestReport)
	require.Same(t, svc, ctrl.Get("c1"))
	require.Equal(t, 0, reports)

	// Before threshold (59s): still no restart.
	now = now.Add(59 * time.Second)
	w.inspect(context.Background(), ctrl, nil, requestReport)
	require.Same(t, svc, ctrl.Get("c1"))
	require.Equal(t, 0, reports)

	// At threshold (60s): triggers rebuild/restart.
	now = now.Add(1 * time.Second)
	w.inspect(context.Background(), ctrl, nil, requestReport)
	rebuilt1 := ctrl.Get("c1")
	require.NotSame(t, svc, rebuilt1)
	require.Equal(t, 1, reports)
	require.Equal(t, 2*time.Minute, w.states["c1"].backoff)

	// Replace with another unhealthy fake service to verify backoff gates second restart.
	svc2 := &fakeWatchdogClientSvc{}
	svc2.setStatus("web", "", "")
	require.NoError(t, ctrl.WithClientLock("c1", func(i app.FRPClientInstance) error {
		i.Add(svc2)
		i.Run(context.Background())
		return nil
	}))

	// 120s later: threshold passed (60s) and initial backoff passed (60s) -> second restart?
	// Check: firstUnhealthyAt gets set at now (T+60s), wait 59s (T+119s) -> still blocked.
	now = now.Add(30 * time.Second) // T+90s: firstUnhealthyAt set to T+90s
	w.inspect(context.Background(), ctrl, nil, requestReport)
	require.Same(t, svc2, ctrl.Get("c1"))

	now = now.Add(60 * time.Second) // T+150s: unhealthy 60s and >= nextRestartAt (T+120s)
	w.inspect(context.Background(), ctrl, nil, requestReport)
	require.NotSame(t, svc2, ctrl.Get("c1"))
	require.Equal(t, 2, reports)
	require.Equal(t, 4*time.Minute, w.states["c1"].backoff)

	// Recovery resets state and backoff.
	svc3 := &fakeWatchdogClientSvc{}
	svc3.setStatus("web", proxy.ProxyPhaseRunning, "")
	require.NoError(t, ctrl.WithClientLock("c1", func(i app.FRPClientInstance) error {
		i.Add(svc3)
		i.Run(context.Background())
		return nil
	}))
	w.inspect(context.Background(), ctrl, nil, requestReport)
	_, exists := w.states["c1"]
	require.False(t, exists)
}

func TestFRPCWatchdog_IgnoresCheckFailedStoppedAndApplyError(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	w := newFRPCWatchdog()
	w.now = func() time.Time { return now }

	// check failed (local healthCheck) must NOT restart
	checkSvc := &fakeWatchdogClientSvc{}
	checkSvc.setStatus("web", proxy.ProxyPhaseCheckFailed, "local service down")
	ctrlCheck := setupWatchdogTestClient(t, "check", checkSvc, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, "")
	w.inspect(context.Background(), ctrlCheck, nil, nil)
	now = now.Add(5 * time.Minute)
	w.inspect(context.Background(), ctrlCheck, nil, nil)
	require.Same(t, checkSvc, ctrlCheck.Get("check"))

	// STOPPED desired state must NOT restart
	stoppedSvc := &fakeWatchdogClientSvc{}
	stoppedSvc.setStatus("web", proxy.ProxyPhaseStartErr, "err")
	ctrlStopped := setupWatchdogTestClient(t, "stopped", stoppedSvc, pb.FRPDesiredState_FRP_DESIRED_STATE_STOPPED, "")
	w.inspect(context.Background(), ctrlStopped, nil, nil)
	now = now.Add(5 * time.Minute)
	w.inspect(context.Background(), ctrlStopped, nil, nil)
	require.Same(t, stoppedSvc, ctrlStopped.Get("stopped"))

	// ApplyError != "" must NOT restart
	errSvc := &fakeWatchdogClientSvc{}
	errSvc.setStatus("web", proxy.ProxyPhaseStartErr, "err")
	ctrlErr := setupWatchdogTestClient(t, "applyerr", errSvc, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, "bad config")
	w.inspect(context.Background(), ctrlErr, nil, nil)
	now = now.Add(5 * time.Minute)
	w.inspect(context.Background(), ctrlErr, nil, nil)
	require.Same(t, errSvc, ctrlErr.Get("applyerr"))
}

func TestFRPCWatchdog_NotRunningTriggersSync(t *testing.T) {
	ctrl := setupWatchdogTestClient(t, "exited", nil, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, "")
	syncs := 0
	w := newFRPCWatchdog()
	w.inspect(context.Background(), ctrl, func() { syncs++ }, nil)
	require.Equal(t, 1, syncs)
}

func TestFRPCWatchdog_DoubleCheckSkipsRecoveredClient(t *testing.T) {
	svc := &fakeWatchdogClientSvc{}
	svc.setStatus("web", proxy.ProxyPhaseRunning, "")
	ctrl := setupWatchdogTestClient(t, "recovered", svc, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, "")

	restarted, err := restartUnhealthyFRPClient(context.Background(), ctrl, "recovered", 1)
	require.NoError(t, err)
	require.False(t, restarted)
	require.Same(t, svc, ctrl.Get("recovered"))

	// Sanity check helper ignores running and check failed.
	bad := unhealthyProxyDescriptions([]*pb.ProxyWorkingStatus{
		{Name: newString("a"), Status: newString(proxy.ProxyPhaseRunning)},
		{Name: newString("b"), Status: newString(proxy.ProxyPhaseCheckFailed)},
		{Name: newString("c"), Status: newString(proxy.ProxyPhaseWaitStart)},
	})
	require.Len(t, bad, 1)
	require.Contains(t, bad[0], "c")
	_ = v1.ProxyBaseConfig{}
}

func newString(s string) *string { return &s }
