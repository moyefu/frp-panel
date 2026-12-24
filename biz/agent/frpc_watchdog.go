package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/frpc"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/fatedier/frp/client/proxy"
)

const (
	frpcWatchdogCheckInterval      = 15 * time.Second
	frpcWatchdogUnhealthyThreshold = 60 * time.Second
	frpcWatchdogInitialBackoff     = 1 * time.Minute
	frpcWatchdogMaxBackoff         = 5 * time.Minute
)

type frpcWatchdogState struct {
	firstUnhealthyAt time.Time
	nextRestartAt    time.Time
	backoff          time.Duration
}

type frpcWatchdog struct {
	now                func() time.Time
	unhealthyThreshold time.Duration
	initialBackoff     time.Duration
	maxBackoff         time.Duration
	states             map[string]*frpcWatchdogState
}

func newFRPCWatchdog() *frpcWatchdog {
	return &frpcWatchdog{
		now:                time.Now,
		unhealthyThreshold: frpcWatchdogUnhealthyThreshold,
		initialBackoff:     frpcWatchdogInitialBackoff,
		maxBackoff:         frpcWatchdogMaxBackoff,
		states:             make(map[string]*frpcWatchdogState),
	}
}

func isHealthyOrIgnoredPhase(phase string) bool {
	return phase == proxy.ProxyPhaseRunning || phase == proxy.ProxyPhaseCheckFailed
}

func unhealthyProxyDescriptions(proxies []*pb.ProxyWorkingStatus) []string {
	var bad []string
	for _, p := range proxies {
		if p == nil {
			continue
		}
		if isHealthyOrIgnoredPhase(p.GetStatus()) {
			continue
		}
		bad = append(bad, fmt.Sprintf("%s(status=%q,err=%q)", p.GetName(), p.GetStatus(), p.GetErr()))
	}
	return bad
}

func isClientUnhealthy(rt *pb.FRPClientRuntimeInfo) (bool, []string) {
	if rt == nil || rt.DesiredState != pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING || rt.ApplyError != "" || rt.AppliedVersion < 1 {
		return false, nil
	}
	if !rt.Running {
		return true, []string{"frpc not running"}
	}
	if len(rt.Proxies) == 0 {
		return false, nil
	}
	bad := unhealthyProxyDescriptions(rt.Proxies)
	if len(bad) > 0 {
		return true, bad
	}
	return false, nil
}

func (w *frpcWatchdog) inspect(root context.Context, ctrl app.FRPClientManager, requestSync func(), requestReport func()) {
	if root.Err() != nil || ctrl == nil {
		return
	}
	now := w.now()
	ids := ctrl.List()
	present := make(map[string]struct{}, len(ids))

	for _, id := range ids {
		present[id] = struct{}{}
		rt, ok := ctrl.TryGetRuntime(id)
		if !ok {
			continue
		}
		if rt.DesiredState != pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING || rt.ApplyError != "" || rt.AppliedVersion < 1 {
			delete(w.states, id)
			continue
		}
		if !rt.Running {
			if requestSync != nil {
				requestSync()
			}
			continue
		}
		unhealthy, badProxies := isClientUnhealthy(rt)
		if !unhealthy {
			delete(w.states, id)
			continue
		}

		st := w.states[id]
		if st == nil {
			st = &frpcWatchdogState{}
			w.states[id] = st
		}
		if st.firstUnhealthyAt.IsZero() {
			st.firstUnhealthyAt = now
		}
		unhealthyFor := now.Sub(st.firstUnhealthyAt)
		if unhealthyFor < w.unhealthyThreshold {
			continue
		}
		if !st.nextRestartAt.IsZero() && now.Before(st.nextRestartAt) {
			continue
		}

		backoff := st.backoff
		if backoff <= 0 {
			backoff = w.initialBackoff
		}
		logger.Logger(root).Warnf("frpc watchdog rebuilding client [%s] after %s unhealthy (proxies=%v, next_backoff=%s)",
			id, unhealthyFor.Round(time.Second), badProxies, backoff)

		restarted, err := restartUnhealthyFRPClient(root, ctrl, id, rt.AppliedVersion)
		if err != nil {
			logger.Logger(root).WithError(err).Warnf("frpc watchdog restart failed for client [%s]", id)
		}
		if restarted || err != nil {
			st.firstUnhealthyAt = time.Time{}
			st.nextRestartAt = now.Add(backoff)
			nextBackoff := backoff * 2
			if nextBackoff > w.maxBackoff {
				nextBackoff = w.maxBackoff
			}
			st.backoff = nextBackoff
			if restarted && requestReport != nil {
				requestReport()
			}
		} else {
			delete(w.states, id)
		}
	}

	for id := range w.states {
		if _, ok := present[id]; !ok {
			delete(w.states, id)
		}
	}
}

func restartUnhealthyFRPClient(root context.Context, ctrl app.FRPClientManager, id string, expectedVersion int64) (bool, error) {
	var restarted bool
	err := ctrl.WithClientLock(id, func(i app.FRPClientInstance) error {
		if err := root.Err(); err != nil {
			return err
		}
		rt := i.RuntimeInfo()
		if rt.DesiredState != pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING || rt.AppliedVersion != expectedVersion || rt.ApplyError != "" {
			return nil
		}
		cfg := i.CurrentConfig()
		if cfg == nil {
			return nil
		}
		clientSvc := i.Get()
		if i.Running() && clientSvc != nil {
			stillUnhealthy := false
			for _, p := range cfg.Proxies {
				name := p.GetBaseConfig().Name
				observed, ok := clientSvc.GetProxyStatus(name)
				if !ok || !isHealthyOrIgnoredPhase(observed.Phase) {
					stillUnhealthy = true
					break
				}
			}
			if !stillUnhealthy {
				return nil
			}
		}

		i.Stop()
		newClient, err := frpc.NewFRPClientService(cfg.Common, cfg.Proxies, cfg.Visitors)
		if err != nil {
			return err
		}
		i.Add(newClient)
		i.Run(root)
		restarted = true
		return nil
	})
	return restarted, err
}

func (c *agentControllerImpl) runFRPClientWatchdog(ctx context.Context) {
	watchdog := newFRPCWatchdog()
	ticker := time.NewTicker(frpcWatchdogCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if c.agentStopped.Load() {
				continue
			}
			watchdog.inspect(ctx, c.appInstance.GetFRPClientManager(), c.RequestSync, c.RequestReport)
		}
	}
}
