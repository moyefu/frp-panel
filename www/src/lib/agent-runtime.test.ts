import assert from "node:assert/strict"
import { test } from "node:test"
import { getOSLabel, getOSPlatformDetail } from "./agent-runtime"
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
