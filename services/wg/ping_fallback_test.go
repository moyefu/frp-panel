package wg

import (
	"encoding/hex"
	"errors"
	"reflect"
	"testing"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
)

func TestRunICMPPingerWithFallback(t *testing.T) {
	t.Run("succeeds on initial attempt", func(t *testing.T) {
		var attempts []bool
		err := runICMPPingerWithFallback(true, func(privileged bool) error {
			attempts = append(attempts, privileged)
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(attempts, []bool{true}) {
			t.Fatalf("attempts=%v want=[true]", attempts)
		}
	})

	t.Run("privileged fails then unprivileged succeeds", func(t *testing.T) {
		var attempts []bool
		err := runICMPPingerWithFallback(true, func(privileged bool) error {
			attempts = append(attempts, privileged)
			if privileged {
				return errors.New("operation not permitted")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(attempts, []bool{true, false}) {
			t.Fatalf("attempts=%v want=[true false]", attempts)
		}
	})

	t.Run("unprivileged fails then privileged succeeds", func(t *testing.T) {
		var attempts []bool
		err := runICMPPingerWithFallback(false, func(privileged bool) error {
			attempts = append(attempts, privileged)
			if !privileged {
				return errors.New("permission denied")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(attempts, []bool{false, true}) {
			t.Fatalf("attempts=%v want=[false true]", attempts)
		}
	})

	t.Run("both fail returns first error", func(t *testing.T) {
		firstErr := errors.New("first")
		secondErr := errors.New("second")
		var attempts []bool
		err := runICMPPingerWithFallback(true, func(privileged bool) error {
			attempts = append(attempts, privileged)
			if privileged {
				return firstErr
			}
			return secondErr
		})
		if !errors.Is(err, firstErr) {
			t.Fatalf("got err=%v want=%v", err, firstErr)
		}
		if !reflect.DeepEqual(attempts, []bool{true, false}) {
			t.Fatalf("attempts=%v want=[true false]", attempts)
		}
	})
}

func TestCollectVirtualAddrPingTargets(t *testing.T) {
	priv1, err := wgtypes.GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	pub1 := priv1.PublicKey()
	pub1B64 := pub1.String()
	pub1Hex := hex.EncodeToString(pub1[:])

	priv2, err := wgtypes.GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	pub2B64 := priv2.PublicKey().String()

	makeCfg := func(peers ...*pb.WireGuardPeerConfig) *defs.WireGuardConfig {
		return &defs.WireGuardConfig{
			WireGuardConfig: &pb.WireGuardConfig{Peers: peers},
		}
	}

	t.Run("active peer included even when runtime endpoint map is empty", func(t *testing.T) {
		calls := 0
		p := newPingTestWG()
		p.snapshotPeerEndpoints = func() map[string]struct{} {
			calls++
			return map[string]struct{}{}
		}
		cfg := makeCfg(&pb.WireGuardPeerConfig{
			PublicKey:  pub1B64,
			VirtualIp:  "10.10.0.1",
			AllowedIps: []string{"10.10.0.1/32"},
			Endpoint:   &pb.Endpoint{Host: "1.2.3.4", Port: 51820},
		})
		got := p.collectVirtualAddrPingTargets(cfg)
		if !reflect.DeepEqual(got, []string{"10.10.0.1"}) {
			t.Fatalf("got=%v want=[10.10.0.1]", got)
		}
		if calls != 0 {
			t.Fatalf("snapshotPeerEndpoints called %d times, want 0", calls)
		}
	})

	t.Run("passive peer skipped when runtime endpoint map is empty or nil", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			ret  map[string]struct{}
		}{
			{name: "empty", ret: map[string]struct{}{}},
			{name: "nil", ret: nil},
		} {
			t.Run(tc.name, func(t *testing.T) {
				calls := 0
				p := newPingTestWG()
				p.snapshotPeerEndpoints = func() map[string]struct{} {
					calls++
					return tc.ret
				}
				cfg := makeCfg(
					&pb.WireGuardPeerConfig{
						PublicKey:  pub1B64,
						VirtualIp:  "10.10.0.25",
						AllowedIps: []string{"10.10.0.25/32"},
					},
					&pb.WireGuardPeerConfig{
						PublicKey:  pub2B64,
						VirtualIp:  "10.10.0.100",
						AllowedIps: []string{"10.10.0.100/32"},
					},
				)
				got := p.collectVirtualAddrPingTargets(cfg)
				if len(got) != 0 {
					t.Fatalf("got=%v want empty", got)
				}
				if calls != 1 {
					t.Fatalf("snapshotPeerEndpoints called %d times, want 1", calls)
				}
			})
		}
	})

	t.Run("passive peer included with lowercase hex key (embedded UAPI)", func(t *testing.T) {
		p := newPingTestWG()
		p.snapshotPeerEndpoints = func() map[string]struct{} {
			return map[string]struct{}{pub1Hex: {}}
		}
		cfg := makeCfg(&pb.WireGuardPeerConfig{
			PublicKey:  pub1B64,
			VirtualIp:  "10.10.0.25",
			AllowedIps: []string{"10.10.0.25/32"},
		})
		got := p.collectVirtualAddrPingTargets(cfg)
		if !reflect.DeepEqual(got, []string{"10.10.0.25"}) {
			t.Fatalf("got=%v want=[10.10.0.25]", got)
		}
	})

	t.Run("passive peer included with base64 key (kernel wgctrl)", func(t *testing.T) {
		p := newPingTestWG()
		p.snapshotPeerEndpoints = func() map[string]struct{} {
			return map[string]struct{}{pub1B64: {}}
		}
		cfg := makeCfg(&pb.WireGuardPeerConfig{
			PublicKey:  pub1B64,
			VirtualIp:  "10.10.0.100",
			AllowedIps: []string{"10.10.0.100/32"},
		})
		got := p.collectVirtualAddrPingTargets(cfg)
		if !reflect.DeepEqual(got, []string{"10.10.0.100"}) {
			t.Fatalf("got=%v want=[10.10.0.100]", got)
		}
	})

	t.Run("passive peer with empty or invalid public key does not panic and is skipped", func(t *testing.T) {
		p := newPingTestWG()
		p.snapshotPeerEndpoints = func() map[string]struct{} {
			return map[string]struct{}{pub1Hex: {}}
		}
		cfg := makeCfg(
			&pb.WireGuardPeerConfig{
				PublicKey:  "",
				VirtualIp:  "10.10.0.10",
				AllowedIps: []string{"10.10.0.10/32"},
			},
			&pb.WireGuardPeerConfig{
				PublicKey:  "not-a-valid-key",
				VirtualIp:  "10.10.0.11",
				AllowedIps: []string{"10.10.0.11/32"},
			},
		)
		got := p.collectVirtualAddrPingTargets(cfg)
		if len(got) != 0 {
			t.Fatalf("got=%v want empty", got)
		}
	})

	t.Run("passive peer included when snapshotPeerEndpoints is nil", func(t *testing.T) {
		p := newPingTestWG()
		cfg := makeCfg(&pb.WireGuardPeerConfig{
			PublicKey:  pub1B64,
			VirtualIp:  "10.10.0.25",
			AllowedIps: []string{"10.10.0.25/32"},
		})
		got := p.collectVirtualAddrPingTargets(cfg)
		if !reflect.DeepEqual(got, []string{"10.10.0.25"}) {
			t.Fatalf("got=%v want=[10.10.0.25]", got)
		}
	})

	t.Run("skips empty AllowedIps, empty VirtualIp, and gvisor mode", func(t *testing.T) {
		calls := 0
		p := newPingTestWG()
		p.snapshotPeerEndpoints = func() map[string]struct{} {
			calls++
			return map[string]struct{}{pub1B64: {}}
		}
		cfg := makeCfg(
			&pb.WireGuardPeerConfig{
				PublicKey: pub1B64,
				VirtualIp: "10.10.0.20",
			},
			&pb.WireGuardPeerConfig{
				PublicKey:  pub1B64,
				VirtualIp:  "",
				AllowedIps: []string{"10.10.0.21/32"},
			},
		)
		if got := p.collectVirtualAddrPingTargets(cfg); len(got) != 0 {
			t.Fatalf("got=%v want empty", got)
		}
		if calls != 0 {
			t.Fatalf("snapshotPeerEndpoints called %d times, want 0", calls)
		}

		p.useGvisorNet = true
		cfgWithPeer := makeCfg(&pb.WireGuardPeerConfig{
			PublicKey:  pub1B64,
			VirtualIp:  "10.10.0.22",
			AllowedIps: []string{"10.10.0.22/32"},
			Endpoint:   &pb.Endpoint{Host: "1.2.3.4", Port: 51820},
		})
		if got := p.collectVirtualAddrPingTargets(cfgWithPeer); len(got) != 0 {
			t.Fatalf("gvisor got=%v want empty", got)
		}
		if calls != 0 {
			t.Fatalf("snapshotPeerEndpoints called %d times in gvisor mode, want 0", calls)
		}
	})
}
