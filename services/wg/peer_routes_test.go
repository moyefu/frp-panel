package wg

import (
	"errors"
	"net/netip"
	"reflect"
	"testing"

	"github.com/VaalaCat/frp-panel/pb"
)

func TestCollectDesiredExternalPeerRoutes(t *testing.T) {
	peers := []*pb.WireGuardPeerConfig{
		{
			Endpoint: &pb.Endpoint{Host: "203.0.113.10", Port: 51820},
			AllowedIps: []string{
				"10.10.0.1/32",
				"10.10.0.2/32",
				"192.168.3.0/24",
				"192.168.1.5/24", // non-canonical host bits should normalize to 192.168.1.0/24
				"192.168.3.0/24", // duplicate
				"0.0.0.0/0",      // never hijack default route
				"::/0",
				"203.0.113.0/24", // contains peer endpoint IP 203.0.113.10
				"invalid-cidr",
			},
		},
		{
			AllowedIps: []string{"172.20.0.0/16"},
		},
	}

	got := collectDesiredExternalPeerRoutes("10.10.0.3/24", peers, nil)
	want := []netip.Prefix{
		netip.MustParsePrefix("172.20.0.0/16"),
		netip.MustParsePrefix("192.168.1.0/24"),
		netip.MustParsePrefix("192.168.3.0/24"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}

	// Host already directly connected to 192.168.3.0/24 must skip it while keeping 192.168.1.0/24.
	hostLocal := []netip.Prefix{netip.MustParsePrefix("192.168.3.0/24")}
	gotFiltered := collectDesiredExternalPeerRoutes("10.10.0.100/24", peers, hostLocal)
	wantFiltered := []netip.Prefix{
		netip.MustParsePrefix("172.20.0.0/16"),
		netip.MustParsePrefix("192.168.1.0/24"),
	}
	if !reflect.DeepEqual(gotFiltered, wantFiltered) {
		t.Fatalf("filtered got %v want %v", gotFiltered, wantFiltered)
	}
}

func TestPeerRouteSyncer_DiffRetryAndCleanup(t *testing.T) {
	var added []netip.Prefix
	var deleted []netip.Prefix
	failOnce := map[netip.Prefix]bool{
		netip.MustParsePrefix("192.168.3.0/24"): true,
	}

	s := &peerRouteSyncer{
		applied:       make(map[string][]netip.Prefix),
		hostSubnetsFn: func(string) []netip.Prefix { return nil },
		replaceFn: func(_ string, p netip.Prefix) error {
			if failOnce[p] {
				delete(failOnce, p)
				return errors.New("temporary failure")
			}
			added = append(added, p)
			return nil
		},
		deleteFn: func(_ string, p netip.Prefix) error {
			deleted = append(deleted, p)
			return nil
		},
	}

	peers1 := []*pb.WireGuardPeerConfig{{AllowedIps: []string{"192.168.1.0/24", "192.168.3.0/24"}}}
	err := s.Sync("wg0", "10.10.0.3/24", peers1, nil)
	if err == nil {
		t.Fatalf("expected error from temporary failure on 192.168.3.0/24")
	}
	if !reflect.DeepEqual(added, []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24")}) {
		t.Fatalf("unexpected added after first sync: %v", added)
	}

	// Retry should only re-add 192.168.3.0/24 and succeed.
	added = nil
	if err := s.Sync("wg0", "10.10.0.3/24", peers1, nil); err != nil {
		t.Fatalf("retry sync failed: %v", err)
	}
	if !reflect.DeepEqual(added, []netip.Prefix{netip.MustParsePrefix("192.168.3.0/24")}) {
		t.Fatalf("unexpected added on retry: %v", added)
	}

	// Identical sync is a no-op.
	added = nil
	deleted = nil
	if err := s.Sync("wg0", "10.10.0.3/24", peers1, nil); err != nil {
		t.Fatalf("noop sync failed: %v", err)
	}
	if len(added) != 0 || len(deleted) != 0 {
		t.Fatalf("expected noop sync, added=%v deleted=%v", added, deleted)
	}

	// Update replaces 192.168.1.0/24 with 172.16.0.0/16 without touching 192.168.3.0/24.
	peers2 := []*pb.WireGuardPeerConfig{{AllowedIps: []string{"172.16.0.0/16", "192.168.3.0/24"}}}
	if err := s.Sync("wg0", "10.10.0.3/24", peers2, nil); err != nil {
		t.Fatalf("update sync failed: %v", err)
	}
	if !reflect.DeepEqual(deleted, []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24")}) {
		t.Fatalf("unexpected deleted: %v", deleted)
	}
	if !reflect.DeepEqual(added, []netip.Prefix{netip.MustParsePrefix("172.16.0.0/16")}) {
		t.Fatalf("unexpected added: %v", added)
	}

	// Cleanup removes all remaining applied routes and clears state.
	deleted = nil
	if err := s.Cleanup("wg0", nil); err != nil {
		t.Fatalf("cleanup failed: %v", err)
	}
	wantCleaned := []netip.Prefix{
		netip.MustParsePrefix("172.16.0.0/16"),
		netip.MustParsePrefix("192.168.3.0/24"),
	}
	if !reflect.DeepEqual(deleted, wantCleaned) {
		t.Fatalf("cleanup deleted got %v want %v", deleted, wantCleaned)
	}
	if len(s.applied["wg0"]) != 0 {
		t.Fatalf("expected applied map cleared after cleanup, got %v", s.applied["wg0"])
	}
}
