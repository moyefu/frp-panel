import assert from "node:assert/strict"
import { test } from "node:test"
import {
  compareSemver,
  formatUpgradePhaseLabel,
  isAgentUpgradeAvailable,
  isBatchUpgradeCandidate,
  isLegacyRepoVersion,
  isSameSemverVersion,
  isUpgradeAlreadySatisfied,
  isUpgradeTargetOutdated,
  parseSemver,
  resolveUpgradeTargetVersion,
} from "./version"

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

test("resolves upgrade target version from valid semver candidates", () => {
  assert.equal(
    resolveUpgradeTargetVersion("v0.2.3", "v0.2.2", "v0.2.1"),
    "v0.2.3"
  )
  assert.equal(
    resolveUpgradeTargetVersion("latest", "v0.2.2", "v0.2.1"),
    "v0.2.2"
  )
  assert.equal(
    resolveUpgradeTargetVersion("latest", "alpha", "v0.2.1"),
    "v0.2.1"
  )
  assert.equal(
    resolveUpgradeTargetVersion("latest", "alpha", "dev"),
    undefined
  )
})

test("filters batch upgrade candidates strictly between v0.2.0 and target", () => {
  assert.equal(isBatchUpgradeCandidate("v0.1.38", "v0.2.3"), false)
  assert.equal(isBatchUpgradeCandidate("v0.2.0", "v0.2.3"), false)
  assert.equal(isBatchUpgradeCandidate("v0.2.1", "v0.2.3"), true)
  assert.equal(isBatchUpgradeCandidate("v0.2.2", "v0.2.3"), true)
  assert.equal(isBatchUpgradeCandidate("v0.2.2", "v0.2.2"), false)
  assert.equal(isBatchUpgradeCandidate("v0.2.3", "v0.2.3"), false)
  assert.equal(isBatchUpgradeCandidate("dev", "v0.2.3"), false)
  assert.equal(isBatchUpgradeCandidate("", "v0.2.3"), false)
  assert.equal(isBatchUpgradeCandidate("v0.2.1", ""), false)

  assert.equal(isLegacyRepoVersion("v0.1.38"), true)
  assert.equal(isLegacyRepoVersion("v0.2.0"), true)
  assert.equal(isLegacyRepoVersion("v0.2.1"), false)
  assert.equal(isLegacyRepoVersion("dev"), false)
})

test("detects identical semver versions for skip-same-version check", () => {
  assert.equal(isSameSemverVersion("v0.2.3", "v0.2.3"), true)
  assert.equal(isSameSemverVersion("0.2.3", "v0.2.3"), true)
  assert.equal(isSameSemverVersion("v0.2.3-local", "v0.2.3"), false)
  assert.equal(isSameSemverVersion("v0.2.2", "v0.2.3"), false)
  assert.equal(isSameSemverVersion("v0.2.3", "latest"), false)
  assert.equal(isSameSemverVersion("", "v0.2.3"), false)
})

test("checks outdated targets, satisfied upgrades, and formats phase labels", () => {
  assert.equal(isUpgradeTargetOutdated("v0.2.2", "v0.2.3"), true)
  assert.equal(isUpgradeTargetOutdated("v0.2.3", "v0.2.3"), false)
  assert.equal(isUpgradeTargetOutdated("v0.2.4", "v0.2.3"), false)
  assert.equal(isUpgradeTargetOutdated("latest", "v0.2.3"), false)
  assert.equal(isUpgradeTargetOutdated("", "v0.2.3"), false)

  assert.equal(isUpgradeAlreadySatisfied("v0.2.2", "v0.2.2"), true)
  assert.equal(isUpgradeAlreadySatisfied("v0.2.3", "v0.2.2"), true)
  assert.equal(isUpgradeAlreadySatisfied("v0.2.1", "v0.2.2"), false)
  assert.equal(isUpgradeAlreadySatisfied("v0.2.1", "latest"), false)
  assert.equal(isUpgradeAlreadySatisfied("", "v0.2.2"), false)

  assert.equal(formatUpgradePhaseLabel("已下发", "v0.2.2"), "已下发 v0.2.2")
  assert.equal(
    formatUpgradePhaseLabel("下载中", "v0.2.3", 45, true),
    "下载中 v0.2.3 45%"
  )
  assert.equal(
    formatUpgradePhaseLabel("下载中", "v0.2.3", 120, true),
    "下载中 v0.2.3 100%"
  )
  assert.equal(formatUpgradePhaseLabel("升级失败", "v0.2.2"), "升级失败 v0.2.2")
  assert.equal(formatUpgradePhaseLabel("已下发"), "已下发")
  assert.equal(formatUpgradePhaseLabel("下载中", "", 30, true), "下载中 30%")
})
