//go:build !linux && !windows

package wg

import "net/netip"

func replaceOSPeerRoute(_ string, _ netip.Prefix) error { return nil }
func deleteOSPeerRoute(_ string, _ netip.Prefix) error  { return nil }
