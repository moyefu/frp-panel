import assert from "node:assert/strict"
import test from "node:test"
import type { TFunction } from "i18next"
import {
  formatWireGuardDiagnoseError,
  formatWireGuardRelayReason,
} from "./wireguard-error"

const t = ((key: string, values?: Record<string, unknown>) =>
  values ? `${key}:${JSON.stringify(values)}` : key) as unknown as TFunction

test("formatWireGuardRelayReason translates known backend reasons", () => {
  assert.equal(formatWireGuardRelayReason("", t), "")
  assert.equal(
    formatWireGuardRelayReason(
      "windows: relay/forwarding not supported in phase 1",
      t
    ),
    "wg.errors.relayWindowsUnsupported"
  )
  assert.equal(
    formatWireGuardRelayReason("unsupported platform", t),
    "wg.errors.relayUnsupportedPlatform"
  )
  assert.equal(
    formatWireGuardRelayReason(
      "openwrt fw4 detected: interface wg0 is not assigned to any firewall zone in /etc/config/firewall; add a zone with device 'wg0' so fw4 does not reject tunnel traffic",
      t
    ),
    'wg.errors.relayOpenWrtFw4Zone:{"iface":"wg0"}'
  )
  assert.equal(
    formatWireGuardRelayReason(
      "write /proc/sys/net/ipv4/conf/wg0/forwarding: permission denied",
      t
    ),
    'wg.errors.relaySysctlWriteFailed:{"path":"/proc/sys/net/ipv4/conf/wg0/forwarding","detail":"permission denied"}'
  )
})

test("formatWireGuardRelayReason preserves unknown reasons unchanged", () => {
  const raw = "unexpected relay failure"
  assert.equal(formatWireGuardRelayReason(raw, t), raw)
})

test("formatWireGuardDiagnoseError translates known diagnose errors", () => {
  assert.equal(formatWireGuardDiagnoseError("", t), "")
  assert.equal(
    formatWireGuardDiagnoseError("socket: permission denied", t),
    "wg.errors.diagnosePermissionDenied"
  )
  assert.equal(
    formatWireGuardDiagnoseError(
      "listen ip4:icmp 0.0.0.0: socket:  permission denied",
      t
    ),
    "wg.errors.diagnosePermissionDenied"
  )
  assert.equal(
    formatWireGuardDiagnoseError("no icmp reply", t),
    "wg.errors.diagnoseNoIcmpReply"
  )
  assert.equal(
    formatWireGuardDiagnoseError(
      "target is not covered by any peer allowed ips",
      t
    ),
    "wg.errors.diagnoseTargetNotRouted"
  )
  assert.equal(
    formatWireGuardDiagnoseError("port is required for kind=port", t),
    "wg.errors.diagnosePortRequired"
  )
  assert.equal(
    formatWireGuardDiagnoseError("diagnose timed out after 10s", t),
    'wg.errors.diagnoseTimedOut:{"duration":"10s"}'
  )
  assert.equal(
    formatWireGuardDiagnoseError("wireguard 16 is not running on this agent", t),
    'wg.errors.diagnoseInterfaceNotRunning:{"id":"16"}'
  )
})

test("formatWireGuardDiagnoseError preserves unknown errors unchanged", () => {
  const raw = "some unexpected diagnose error"
  assert.equal(formatWireGuardDiagnoseError(raw, t), raw)
})
