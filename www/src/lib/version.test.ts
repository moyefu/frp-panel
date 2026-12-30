import assert from "node:assert/strict"
import { test } from "node:test"
import {
  compareSemver,
  formatUpgradePhaseLabel,
  isAgentUpgradeAvailable,
  isAgentUpgradeIgnored,
  isBatchUpgradeCandidate,
  isLegacyRepoVersion,
  isPrereleaseTagName,
  isSameSemverVersion,
  isUpgradeAlreadySatisfied,
  isUpgradeTargetOutdated,
  parseSemver,
  partitionUpgradeReleases,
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
  assert.equal(compareSemver("v0.2.5-alpha", "v0.2.5-alpha.1"), -1)
  assert.equal(compareSemver("v0.2.5-alpha.2", "v0.2.5-alpha.10"), -1)
  assert.equal(compareSemver("v0.2.5-alpha.10", "v0.2.5-alpha.2"), 1)
  assert.equal(compareSemver("v0.2.5-alpha.2", "v0.2.5"), -1)
  assert.equal(compareSemver("dev", "v0.2.2"), null)
})

test("partitions upgrade releases, hides prereleases by default, filters superseded, and caps at 5", () => {
  assert.equal(isPrereleaseTagName("v0.2.5-alpha.2"), true)
  assert.equal(isPrereleaseTagName("alpha"), true)
  assert.equal(isPrereleaseTagName("v0.2.4"), false)
  assert.equal(isPrereleaseTagName("latest"), false)

  const sample = [
    { tag_name: "v0.2.3", prerelease: false, published_at: "2026-12-20T00:00:00Z" },
    { tag_name: "v0.2.4", prerelease: false, published_at: "2026-12-25T00:00:00Z" },
    { tag_name: "v0.2.4-alpha.1", prerelease: true, published_at: "2026-12-24T00:00:00Z" },
    { tag_name: "alpha", prerelease: true, published_at: "2026-12-24T12:00:00Z" },
    { tag_name: "v0.2.5-alpha", prerelease: true, published_at: "2026-12-26T00:00:00Z" },
    { tag_name: "v0.2.5-alpha.1", prerelease: true, published_at: "2026-12-26T01:00:00Z" },
    { tag_name: "v0.2.5-alpha.2", prerelease: true, published_at: "2026-12-27T00:00:00Z" },
    { tag_name: "v0.2.5-alpha.3", prerelease: true, published_at: "2026-12-27T01:00:00Z" },
    { tag_name: "v0.2.5-alpha.4", prerelease: true, published_at: "2026-12-27T02:00:00Z" },
    { tag_name: "v0.2.5-alpha.10", prerelease: true, published_at: "2026-12-28T00:00:00Z" },
    { tag_name: "v0.2.5-alpha.2", prerelease: true, published_at: "2026-12-27T00:00:00Z" }, // dup
  ]

  const hidden = partitionUpgradeReleases(sample, {
    latestReleaseTag: "v0.2.4",
    includePrereleases: false,
  })
  assert.deepEqual(
    hidden.stable.map((r) => r.tag_name),
    ["v0.2.4", "v0.2.3"]
  )
  assert.deepEqual(hidden.prereleases, [])
  assert.equal(hidden.availablePrereleaseCount, 5)

  const shown = partitionUpgradeReleases(sample, {
    latestReleaseTag: "v0.2.4",
    includePrereleases: true,
  })
  assert.deepEqual(
    shown.prereleases.map((r) => r.tag_name),
    [
      "v0.2.5-alpha.10",
      "v0.2.5-alpha.4",
      "v0.2.5-alpha.3",
      "v0.2.5-alpha.2",
      "v0.2.5-alpha.1",
    ]
  )

  // Once v0.2.5 becomes stable, all v0.2.5-alpha.* and stale rolling alpha are filtered out.
  const afterStable = partitionUpgradeReleases(
    [
      ...sample,
      { tag_name: "v0.2.5", prerelease: false, published_at: "2026-12-29T00:00:00Z" },
    ],
    {
      latestReleaseTag: "v0.2.5",
      includePrereleases: true,
    }
  )
  assert.deepEqual(afterStable.prereleases, [])
  assert.equal(afterStable.availablePrereleaseCount, 0)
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

test("mutes upgrade prompts for equal or older versions and unmutes for newer releases", () => {
  assert.equal(isAgentUpgradeIgnored("", "v0.2.6"), false)
  assert.equal(isAgentUpgradeIgnored("v0.2.6", ""), false)
  assert.equal(isAgentUpgradeIgnored("v0.2.6", "v0.2.6"), true)
  assert.equal(isAgentUpgradeIgnored("0.2.6", "v0.2.6"), true)
  assert.equal(isAgentUpgradeIgnored("v0.2.6", "v0.2.5"), true)
  assert.equal(isAgentUpgradeIgnored("v0.2.6", "v0.2.7"), false)
  assert.equal(isAgentUpgradeIgnored("v0.2.6", "v0.3.0"), false)
  assert.equal(isAgentUpgradeIgnored("custom-tag", "custom-tag"), true)
  assert.equal(isAgentUpgradeIgnored("custom-tag", "v0.2.7"), false)
})
