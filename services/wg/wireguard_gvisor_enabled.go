//go:build !windows && !agent_lite

package wg

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/samber/lo"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

type gvisorState struct {
	gvisorNet *netstack.Net
}

func (w *wireGuard) createGvisorTUN() error {
	log := w.svcLogger.WithField("op", "initWGDevice")
	log.Infof("using gvisor netstack for TUN device")
	prf, err := netip.ParsePrefix(w.ifce.GetLocalAddress())
	if err != nil {
		return errors.Join(fmt.Errorf("parse local addr '%s' for netip", w.ifce.GetLocalAddress()), err)
	}

	addrs := lo.Map(w.ifce.GetDnsServers(), func(s string, _ int) netip.Addr {
		addr, err := netip.ParseAddr(s)
		if err != nil {
			return netip.Addr{}
		}
		return addr
	})
	if len(addrs) == 0 {
		addrs = []netip.Addr{netip.AddrFrom4([4]byte{1, 2, 4, 8})}
	}
	log.Debugf("create netstack TUN with addr '%s' and dns servers '%v'", prf.Addr().String(), addrs)
	w.tunDevice, w.gvisorNet, err = netstack.CreateNetTUN([]netip.Addr{prf.Addr()}, addrs, 1200)
	if err != nil {
		return errors.Join(fmt.Errorf("create netstack TUN device '%s' (MTU %d) failed", w.ifce.GetInterfaceName(), w.ifce.GetInterfaceMtu()), err)
	}
	return nil
}
