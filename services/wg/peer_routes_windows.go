//go:build windows

package wg

import (
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"strings"
)

func windowsNetshRouteArgs(action, family string, prefix netip.Prefix, ifIndex int) []string {
	nexthop := "0.0.0.0"
	if prefix.Addr().Is6() {
		nexthop = "::"
	}
	return []string{
		"interface", family, action, "route",
		"prefix=" + prefix.String(),
		fmt.Sprintf("interface=%d", ifIndex),
		"nexthop=" + nexthop,
		"store=active",
	}
}

func windowsRouteFamily(prefix netip.Prefix) string {
	if prefix.Addr().Is6() {
		return "ipv6"
	}
	return "ipv4"
}

func replaceOSPeerRoute(ifaceName string, prefix netip.Prefix) error {
	ifc, err := net.InterfaceByName(ifaceName)
	if err != nil {
		return fmt.Errorf("lookup interface %s for route %s: %w", ifaceName, prefix, err)
	}
	family := windowsRouteFamily(prefix)
	addOut, addErr := exec.Command("netsh", windowsNetshRouteArgs("add", family, prefix, ifc.Index)...).CombinedOutput()
	if addErr == nil {
		return nil
	}
	setOut, setErr := exec.Command("netsh", windowsNetshRouteArgs("set", family, prefix, ifc.Index)...).CombinedOutput()
	if setErr == nil {
		return nil
	}
	return fmt.Errorf("netsh add/set route %s on %s (if=%d) failed: add=%v (%s); set=%v (%s)",
		prefix, ifaceName, ifc.Index,
		addErr, strings.TrimSpace(string(addOut)),
		setErr, strings.TrimSpace(string(setOut)))
}

func deleteOSPeerRoute(ifaceName string, prefix netip.Prefix) error {
	ifc, err := net.InterfaceByName(ifaceName)
	if err != nil {
		return nil
	}
	family := windowsRouteFamily(prefix)
	out, delErr := exec.Command("netsh", windowsNetshRouteArgs("delete", family, prefix, ifc.Index)...).CombinedOutput()
	if delErr != nil {
		return fmt.Errorf("netsh delete route %s on %s (if=%d) failed: %v (%s)",
			prefix, ifaceName, ifc.Index, delErr, strings.TrimSpace(string(out)))
	}
	return nil
}
