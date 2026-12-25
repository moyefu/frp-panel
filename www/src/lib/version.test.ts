import assert from "node:assert/strict"
import { test } from "node:test"
import { compareSemver, isAgentUpgradeAvailable, parseSemver } from "./version"

test("parses valid semver strings", () => {
  assert.deepEqual(parseSemver("v0.2.2"), {
    major: 0,
    minor: 2,
    patch: 2,
    prerelease: "",
  })
  assert.deepEqual(parseSemver("0.2.1-test"), {
    major: 0,
    minor: 2,
    patch: 1,
    prerelease: "test",
  })
  assert.deepEqual(parseSemver("v1.10.0+build.1"), {
    major: 1,
    minor: 10,
    patch: 0,
    prerelease: "",
  })
  assert.equal(parseSemver("dev"), null)
  assert.equal(parseSemver("latest"), null)
  assert.equal(parseSemver(""), null)
})

test("compares semver versions numerically and handles prereleases", () => {
  assert.equal(compareSemver("v0.2.1", "v0.2.2"), -1)
  assert.equal(compareSemver("v0.2.2-local", "v0.2.2"), -1)
  assert.equal(compareSemver("v0.2.2", "v0.2.2"), 0)
  assert.equal(compareSemver("v0.2.3", "v0.2.2"), 1)
  assert.equal(compareSemver("v1.10.0", "v1.2.0"), 1)
  assert.equal(compareSemver("dev", "v0.2.2"), null)
})

test("detects when an upgrade is available", () => {
  assert.equal(isAgentUpgradeAvailable("v0.2.1", "v0.2.2"), true)
  assert.equal(isAgentUpgradeAvailable("v0.2.1-test", "v0.2.2"), true)
  assert.equal(isAgentUpgradeAvailable("v0.2.2-local", "v0.2.2"), true)
  assert.equal(isAgentUpgradeAvailable("v0.2.2", "v0.2.2"), false)
  assert.equal(isAgentUpgradeAvailable("v0.2.3", "v0.2.2"), false)
  assert.equal(isAgentUpgradeAvailable("dev", "v0.2.2"), false)
  assert.equal(isAgentUpgradeAvailable("", "v0.2.2"), false)
  assert.equal(isAgentUpgradeAvailable("v0.2.1", ""), false)
})
