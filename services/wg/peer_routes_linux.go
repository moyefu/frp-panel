//go:build linux

package wg

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"syscall"

	"github.com/vishvananda/netlink"
)

func replaceOSPeerRoute(ifaceName string, prefix netip.Prefix) error {
	link, err := netlink.LinkByName(ifaceName)
	if err != nil {
		return fmt.Errorf("lookup link %s for route %s: %w", ifaceName, prefix, err)
	}
	_, dst, err := net.ParseCIDR(prefix.String())
	if err != nil {
		return fmt.Errorf("parse route %s: %w", prefix, err)
	}
	if err := netlink.RouteReplace(&netlink.Route{
		LinkIndex: link.Attrs().Index,
		Dst:       dst,
		Scope:     netlink.SCOPE_LINK,
	}); err != nil {
		return fmt.Errorf("replace route %s dev %s: %w", prefix, ifaceName, err)
	}
	return nil
}

func deleteOSPeerRoute(ifaceName string, prefix netip.Prefix) error {
	link, err := netlink.LinkByName(ifaceName)
	if err != nil {
		var notFound netlink.LinkNotFoundError
		if errors.As(err, &notFound) {
			return nil
		}
		return fmt.Errorf("lookup link %s to delete route %s: %w", ifaceName, prefix, err)
	}
	_, dst, err := net.ParseCIDR(prefix.String())
	if err != nil {
		return fmt.Errorf("parse route %s: %w", prefix, err)
	}
	if err := netlink.RouteDel(&netlink.Route{
		LinkIndex: link.Attrs().Index,
		Dst:       dst,
		Scope:     netlink.SCOPE_LINK,
	}); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("delete route %s dev %s: %w", prefix, ifaceName, err)
	}
	return nil
}
