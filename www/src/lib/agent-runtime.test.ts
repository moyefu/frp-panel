import assert from "node:assert/strict"
import { test } from "node:test"
import {
  getOSIconKind,
  getOSLabel,
  getOSPlatformDetail,
  getRuntimeSummary,
} from "./agent-runtime"
import type { AgentRuntimeEnv } from "./api/agent"

function env(overrides: Partial<AgentRuntimeEnv>): AgentRuntimeEnv {
  return {
    os: "linux",
    arch: "amd64",
    is_container: false,
    has_service_manager: true,
    ...overrides,
  }
}

test("getOSLabel prefers os_pretty, then name+version, then fallback os", () => {
  assert.equal(getOSLabel(undefined), undefined)
  assert.equal(
    getOSLabel(
      env({
        os: "linux",
        os_name: "Ubuntu",
        os_version: "22.04",
        os_pretty: "Ubuntu 22.04",
      })
    ),
    "Ubuntu 22.04"
  )
  assert.equal(
    getOSLabel(
      env({ os: "windows", os_name: "Windows 11", os_version: "23H2" })
    ),
    "Windows 11 23H2"
  )
  assert.equal(getOSLabel(env({ os: "windows" })), "Windows")
  assert.equal(getOSLabel(env({ os: "darwin" })), "macOS")
  assert.equal(getOSLabel(env({ os: "linux" })), "Linux")
  assert.equal(getOSLabel(env({ os: "freebsd" })), "freebsd")
  assert.equal(getOSLabel(env({ os: "" })), undefined)
})

test("getOSPlatformDetail combines OS label and platform", () => {
  assert.equal(
    getOSPlatformDetail(
      env({ os: "linux", arch: "amd64", os_pretty: "Ubuntu 22.04" }),
      "linux/amd64"
    ),
    "Ubuntu 22.04 (linux/amd64)"
  )
  assert.equal(
    getOSPlatformDetail(
      env({ os: "windows", arch: "amd64", os_pretty: "Windows 11 23H2" })
    ),
    "Windows 11 23H2 (windows/amd64)"
  )
  assert.equal(getOSPlatformDetail(undefined, "linux/arm64"), "linux/arm64")
  assert.equal(getOSPlatformDetail(undefined, undefined), undefined)
})

test("getOSIconKind classifies OS and common Linux distros", () => {
  assert.equal(getOSIconKind(undefined), "unknown")
  assert.equal(getOSIconKind(env({ os: "windows" })), "windows")
  assert.equal(
    getOSIconKind(env({ os: "windows", os_pretty: "Windows Server 2022 21H2" })),
    "windows"
  )
  assert.equal(getOSIconKind(env({ os: "darwin" })), "macos")
  assert.equal(
    getOSIconKind(env({ os: "linux", os_pretty: "Ubuntu 24.04" })),
    "ubuntu"
  )
  assert.equal(
    getOSIconKind(env({ os: "linux", os_pretty: "Debian 12" })),
    "debian"
  )
  assert.equal(
    getOSIconKind(env({ os: "linux", os_pretty: "Alpine Linux 3.20" })),
    "alpine"
  )
  assert.equal(
    getOSIconKind(env({ os: "linux", os_pretty: "Arch Linux" })),
    "arch"
  )
  assert.equal(
    getOSIconKind(env({ os: "linux", os_pretty: "Kali GNU/Linux" })),
    "linux"
  )
  assert.equal(getOSIconKind(env({ os: "linux" })), "linux")
  assert.equal(getOSIconKind(env({ os: "freebsd" })), "unknown")
})

test("getRuntimeSummary describes direct-process nodes", () => {
  const t = ((key: string, opts?: Record<string, string>) =>
    opts ? `${key}:${JSON.stringify(opts)}` : key) as unknown as Parameters<
    typeof getRuntimeSummary
  >[1]
  assert.equal(
    getRuntimeSummary(env({ launch_mode: "direct" }), t),
    "agent.runtime.directProcess"
  )
  assert.equal(
    getRuntimeSummary(
      env({
        is_container: true,
        container_runtime: "kubernetes",
        has_service_manager: false,
        launch_mode: "direct",
      }),
      t
    ),
    "agent.runtime.kubernetes · agent.runtime.directProcess"
  )
})
