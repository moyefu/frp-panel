import assert from "node:assert/strict"
import { test } from "node:test"
import {
  defaultWindowsWireGuardMsiUrl,
  isValidWindowsTunnelName,
} from "./wireguard-windows"

test("isValidWindowsTunnelName accepts ASCII tunnel names up to 32 chars", () => {
  assert.equal(isValidWindowsTunnelName("company-wg"), true)
  assert.equal(isValidWindowsTunnelName("wg_0.1+a=b"), true)
  assert.equal(isValidWindowsTunnelName("a".repeat(32)), true)
  assert.equal(isValidWindowsTunnelName("a".repeat(33)), false)
  assert.equal(isValidWindowsTunnelName(""), false)
  assert.equal(isValidWindowsTunnelName("公司(托管)"), false)
  assert.equal(isValidWindowsTunnelName("company wg"), false)
})

test("defaultWindowsWireGuardMsiUrl maps Windows architectures", () => {
  assert.equal(
    defaultWindowsWireGuardMsiUrl("amd64"),
    "https://download.wireguard.com/windows-client/wireguard-amd64-0.5.3.msi"
  )
  assert.equal(
    defaultWindowsWireGuardMsiUrl("arm64"),
    "https://download.wireguard.com/windows-client/wireguard-arm64-0.5.3.msi"
  )
  assert.equal(
    defaultWindowsWireGuardMsiUrl("386"),
    "https://download.wireguard.com/windows-client/wireguard-x86-0.5.3.msi"
  )
  assert.equal(
    defaultWindowsWireGuardMsiUrl(undefined),
    "https://download.wireguard.com/windows-client/wireguard-amd64-0.5.3.msi"
  )
})
