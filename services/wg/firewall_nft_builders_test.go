package wg

import (
	"reflect"
	"strings"
	"testing"
)

func TestNFTFirewallBuildersAndHandleParser(t *testing.T) {
	v4 := buildNFTRelayRulesScript("wg0", "10.10.0.0/24", false)
	for _, want := range []string{
		"add table inet frpp_wg",
		"add chain inet frpp_wg forward",
		`iifname "wg0" ip daddr 10.10.0.0/24 accept comment "frpp:wg0:relay"`,
		`ip saddr 10.10.0.0/24 oifname "wg0" accept comment "frpp:wg0:relay"`,
		`iifname "wg0" oifname "wg0" accept comment "frpp:wg0:relay"`,
	} {
		if !strings.Contains(v4, want) {
			t.Fatalf("missing %q in v4 script:\n%s", want, v4)
		}
	}

	v6 := buildNFTRelayRulesScript("wg0", "fd00::/64", true)
	if !strings.Contains(v6, `iifname "wg0" ip6 daddr fd00::/64 accept comment "frpp:wg0:relay"`) {
		t.Fatalf("unexpected v6 script:\n%s", v6)
	}

	adv := buildNFTAdvertisedRulesScript("wg0", "10.10.0.0/24", []string{"192.168.1.0/24"}, true)
	for _, want := range []string{
		`iifname "wg0" ip daddr 192.168.1.0/24 accept comment "frpp:wg0:adv"`,
		`ip saddr 192.168.1.0/24 oifname "wg0" accept comment "frpp:wg0:adv"`,
		"add table ip frpp_wg_nat",
		`ip saddr 10.10.0.0/24 ip daddr 192.168.1.0/24 oifname != "wg0" masquerade comment "frpp:wg0:adv"`,
	} {
		if !strings.Contains(adv, want) {
			t.Fatalf("missing %q in adv script:\n%s", want, adv)
		}
	}

	advNoNat := buildNFTAdvertisedRulesScript("wg0", "10.10.0.0/24", []string{"192.168.1.0/24"}, false)
	if strings.Contains(advNoNat, "frpp_wg_nat") || strings.Contains(advNoNat, "masquerade") {
		t.Fatalf("masquerade should not appear when disabled:\n%s", advNoNat)
	}

	sample := `table inet frpp_wg {
	chain forward { # handle 1
		type filter hook forward priority filter; policy accept;
		iifname "wg0" ip daddr 10.10.0.0/24 accept comment "frpp:wg0:relay" # handle 12
		ip saddr 10.10.0.0/24 oifname "wg0" accept comment "frpp:wg0:relay" # handle 13
		iifname "wg1" ip daddr 10.20.0.0/24 accept comment "frpp:wg1:relay" # handle 14
	}
}`
	got := parseNFTRuleHandles(sample, "frpp:wg0:relay")
	want := []string{"12", "13"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseNFTRuleHandles got %v want %v", got, want)
	}
	if !isSafeNFTIfaceName("wg0-test_1.2") || isSafeNFTIfaceName(`wg0"; drop`) {
		t.Fatalf("unexpected isSafeNFTIfaceName result")
	}
}
