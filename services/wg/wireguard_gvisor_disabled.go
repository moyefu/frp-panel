//go:build !windows && agent_lite

package wg

import "errors"

type gvisorState struct{}

var errGvisorDisabledInLite = errors.New("gvisor netstack is not included in agent-lite build; use kernel WireGuard or standard agent binary")

func (w *wireGuard) createGvisorTUN() error {
	return errGvisorDisabledInLite
}

func (w *wireGuard) initGvisorNetwork() error {
	return errGvisorDisabledInLite
}

func (w *wireGuard) syncGvisorRoutesLocked() error {
	return nil
}
