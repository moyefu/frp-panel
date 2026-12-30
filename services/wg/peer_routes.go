package wg

import (
	"errors"
	"net"
	"net/netip"
	"sort"
	"sync"

	"github.com/sirupsen/logrus"

	"github.com/VaalaCat/frp-panel/pb"
)

func collectDesiredExternalPeerRoutes(localAddr string, peers []*pb.WireGuardPeerConfig, hostLocalSubnets []netip.Prefix) []netip.Prefix {
	var localPrefix netip.Prefix
	if p, err := netip.ParsePrefix(localAddr); err == nil {
		localPrefix = p.Masked()
	}

	endpointIPs := make([]netip.Addr, 0, len(peers))
	for _, peer := range peers {
		if peer == nil || peer.GetEndpoint() == nil {
			continue
		}
		if addr, err := netip.ParseAddr(peer.GetEndpoint().GetHost()); err == nil {
			endpointIPs = append(endpointIPs, addr.Unmap())
		}
	}

	seen := make(map[netip.Prefix]struct{})
	for _, peer := range peers {
		if peer == nil {
			continue
		}
		for _, raw := range peer.GetAllowedIps() {
			p, err := netip.ParsePrefix(raw)
			if err != nil || p.Bits() == 0 {
				continue
			}
			p = p.Masked()

			if prefixCoveredBy(p, localPrefix) {
				continue
			}
			coveredByHost := false
			for _, hostPrefix := range hostLocalSubnets {
				if prefixCoveredBy(p, hostPrefix) {
					coveredByHost = true
					break
				}
			}
			if coveredByHost {
				continue
			}
			containsEndpoint := false
			for _, epAddr := range endpointIPs {
				if epAddr.Is4() == p.Addr().Is4() && p.Contains(epAddr) {
					containsEndpoint = true
					break
				}
			}
			if containsEndpoint {
				continue
			}
			seen[p] = struct{}{}
		}
	}

	out := make([]netip.Prefix, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

func prefixCoveredBy(candidate, container netip.Prefix) bool {
	if !container.IsValid() {
		return false
	}
	return container.Addr().Is4() == candidate.Addr().Is4() &&
		container.Contains(candidate.Addr()) &&
		candidate.Bits() >= container.Bits()
}

func listHostOtherInterfaceSubnets(excludeIface string) []netip.Prefix {
	ifcs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []netip.Prefix
	for _, ifc := range ifcs {
		if ifc.Name == excludeIface || ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			p, err := netip.ParsePrefix(a.String())
			if err != nil || p.Bits() == 0 {
				continue
			}
			addr := p.Addr().Unmap()
			if addr.IsLoopback() || addr.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, netip.PrefixFrom(addr, p.Bits()).Masked())
		}
	}
	return out
}

type peerRouteSyncer struct {
	mu            sync.Mutex
	applied       map[string][]netip.Prefix
	hostSubnetsFn func(excludeIface string) []netip.Prefix
	replaceFn     func(ifaceName string, prefix netip.Prefix) error
	deleteFn      func(ifaceName string, prefix netip.Prefix) error
}

func newPeerRouteSyncer() *peerRouteSyncer {
	return &peerRouteSyncer{
		applied:       make(map[string][]netip.Prefix),
		hostSubnetsFn: listHostOtherInterfaceSubnets,
		replaceFn:     replaceOSPeerRoute,
		deleteFn:      deleteOSPeerRoute,
	}
}

func (s *peerRouteSyncer) Sync(ifaceName, localAddr string, peers []*pb.WireGuardPeerConfig, log *logrus.Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var hostSubnets []netip.Prefix
	if s.hostSubnetsFn != nil {
		hostSubnets = s.hostSubnetsFn(ifaceName)
	}
	desired := collectDesiredExternalPeerRoutes(localAddr, peers, hostSubnets)
	prev := s.applied[ifaceName]
	if prefixesEqual(prev, desired) {
		return nil
	}

	desiredSet := make(map[netip.Prefix]struct{}, len(desired))
	for _, p := range desired {
		desiredSet[p] = struct{}{}
	}
	prevSet := make(map[netip.Prefix]struct{}, len(prev))
	for _, p := range prev {
		prevSet[p] = struct{}{}
	}

	var errs error
	nextApplied := make([]netip.Prefix, 0, len(desired))

	for _, p := range prev {
		if _, keep := desiredSet[p]; keep {
			nextApplied = append(nextApplied, p)
			continue
		}
		if err := s.deleteFn(ifaceName, p); err != nil {
			errs = errors.Join(errs, err)
			if log != nil {
				log.WithError(err).Warnf("delete peer route %s on %s failed", p, ifaceName)
			}
			nextApplied = append(nextApplied, p)
		}
	}

	for _, p := range desired {
		if _, already := prevSet[p]; already {
			continue
		}
		if err := s.replaceFn(ifaceName, p); err != nil {
			errs = errors.Join(errs, err)
			if log != nil {
				log.WithError(err).Warnf("add peer route %s on %s failed", p, ifaceName)
			}
			continue
		}
		nextApplied = append(nextApplied, p)
	}

	sort.Slice(nextApplied, func(i, j int) bool { return nextApplied[i].String() < nextApplied[j].String() })
	if len(nextApplied) == 0 {
		delete(s.applied, ifaceName)
	} else {
		s.applied[ifaceName] = nextApplied
	}
	return errs
}

func (s *peerRouteSyncer) Cleanup(ifaceName string, log *logrus.Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var errs error
	for _, p := range s.applied[ifaceName] {
		if err := s.deleteFn(ifaceName, p); err != nil {
			errs = errors.Join(errs, err)
			if log != nil {
				log.WithError(err).Warnf("cleanup peer route %s on %s failed", p, ifaceName)
			}
		}
	}
	delete(s.applied, ifaceName)
	return errs
}

func prefixesEqual(a, b []netip.Prefix) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
