//go:build !windows

package wg

import (
	"fmt"
	"net/netip"
	"os/exec"
	"strings"
)

func nftAvailable() bool {
	_, err := exec.LookPath("nft")
	return err == nil
}

func nftExec(script string) error {
	if strings.TrimSpace(script) == "" {
		return nil
	}
	cmd := exec.Command("nft", "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft apply failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func nftDeleteRulesByComment(family, table, chain, comment string) error {
	listCmd := exec.Command("nft", "-a", "list", "chain", family, table, chain)
	out, err := listCmd.CombinedOutput()
	if err != nil {
		msg := string(out)
		if strings.Contains(msg, "No such file or directory") || strings.Contains(msg, "does not exist") {
			return nil
		}
		return fmt.Errorf("nft list chain %s %s %s failed: %w: %s", family, table, chain, err, strings.TrimSpace(msg))
	}
	handles := parseNFTRuleHandles(string(out), comment)
	if len(handles) == 0 {
		return nil
	}
	var b strings.Builder
	for _, h := range handles {
		fmt.Fprintf(&b, "delete rule %s %s %s handle %s\n", family, table, chain, h)
	}
	return nftExec(b.String())
}

func applyNFTRelayRules(iface, cidr string) error {
	if !isSafeNFTIfaceName(iface) {
		return fmt.Errorf("invalid interface name for nftables: %q", iface)
	}
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return fmt.Errorf("parse cidr %q failed: %w", cidr, err)
	}
	_ = nftDeleteRulesByComment("inet", nftFilterTable, "forward", nftRelayComment(iface))
	return nftExec(buildNFTRelayRulesScript(iface, cidr, prefix.Addr().Is6()))
}

func deleteNFTRelayRules(iface string) error {
	if !isSafeNFTIfaceName(iface) {
		return nil
	}
	return nftDeleteRulesByComment("inet", nftFilterTable, "forward", nftRelayComment(iface))
}

func applyNFTAdvertisedRules(iface, networkCIDR string, routes []string, masquerade bool) error {
	if !isSafeNFTIfaceName(iface) {
		return fmt.Errorf("invalid interface name for nftables: %q", iface)
	}
	if err := deleteNFTAdvertisedRules(iface); err != nil {
		return err
	}
	script := buildNFTAdvertisedRulesScript(iface, networkCIDR, routes, masquerade)
	return nftExec(script)
}

func deleteNFTAdvertisedRules(iface string) error {
	if !isSafeNFTIfaceName(iface) {
		return nil
	}
	err1 := nftDeleteRulesByComment("inet", nftFilterTable, "forward", nftAdvertisedComment(iface))
	err2 := nftDeleteRulesByComment("ip", nftNATTable, "postrouting", nftAdvertisedComment(iface))
	if err1 != nil {
		return err1
	}
	return err2
}
