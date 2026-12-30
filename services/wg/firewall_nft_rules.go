package wg

import (
	"fmt"
	"strings"
)

const (
	nftFilterTable = "frpp_wg"
	nftNATTable    = "frpp_wg_nat"
)

func isSafeNFTIfaceName(name string) bool {
	if name == "" || len(name) > 15 {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			continue
		}
		return false
	}
	return true
}

func nftRelayComment(iface string) string {
	return "frpp:" + iface + ":relay"
}

func nftAdvertisedComment(iface string) string {
	return "frpp:" + iface + ":adv"
}

func buildNFTRelayRulesScript(iface, cidr string, isIPv6 bool) string {
	family := "ip"
	if isIPv6 {
		family = "ip6"
	}
	comment := nftRelayComment(iface)
	return fmt.Sprintf(`add table inet %s
add chain inet %s forward { type filter hook forward priority filter; policy accept; }
add rule inet %s forward iifname "%s" %s daddr %s accept comment "%s"
add rule inet %s forward %s saddr %s oifname "%s" accept comment "%s"
add rule inet %s forward iifname "%s" oifname "%s" accept comment "%s"
`,
		nftFilterTable,
		nftFilterTable,
		nftFilterTable, iface, family, cidr, comment,
		nftFilterTable, family, cidr, iface, comment,
		nftFilterTable, iface, iface, comment,
	)
}

func buildNFTAdvertisedRulesScript(iface, networkCIDR string, routes []string, masquerade bool) string {
	var b strings.Builder
	comment := nftAdvertisedComment(iface)
	hasRoute := false
	for _, r := range routes {
		if r == "" {
			continue
		}
		if !hasRoute {
			fmt.Fprintf(&b, "add table inet %s\n", nftFilterTable)
			fmt.Fprintf(&b, "add chain inet %s forward { type filter hook forward priority filter; policy accept; }\n", nftFilterTable)
			if masquerade {
				fmt.Fprintf(&b, "add table ip %s\n", nftNATTable)
				fmt.Fprintf(&b, "add chain ip %s postrouting { type nat hook postrouting priority srcnat; policy accept; }\n", nftNATTable)
			}
			hasRoute = true
		}
		fmt.Fprintf(&b, "add rule inet %s forward iifname \"%s\" ip daddr %s accept comment \"%s\"\n", nftFilterTable, iface, r, comment)
		fmt.Fprintf(&b, "add rule inet %s forward ip saddr %s oifname \"%s\" accept comment \"%s\"\n", nftFilterTable, r, iface, comment)
		if masquerade {
			fmt.Fprintf(&b, "add rule ip %s postrouting ip saddr %s ip daddr %s oifname != \"%s\" masquerade comment \"%s\"\n", nftNATTable, networkCIDR, r, iface, comment)
		}
	}
	return b.String()
}

func parseNFTRuleHandles(listOutput, targetComment string) []string {
	needle := fmt.Sprintf(`comment "%s"`, targetComment)
	var handles []string
	for _, line := range strings.Split(listOutput, "\n") {
		if !strings.Contains(line, needle) {
			continue
		}
		idx := strings.LastIndex(line, "# handle ")
		if idx < 0 {
			continue
		}
		handle := strings.TrimSpace(line[idx+len("# handle "):])
		if handle != "" {
			handles = append(handles, handle)
		}
	}
	return handles
}
