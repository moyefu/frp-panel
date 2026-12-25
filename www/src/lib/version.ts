export type ParsedSemver = {
  major: number
  minor: number
  patch: number
  prerelease: string
}

const SEMVER_RE =
  /^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$/

export function parseSemver(raw?: string): ParsedSemver | null {
  const trimmed = raw?.trim()
  if (!trimmed) return null
  const match = SEMVER_RE.exec(trimmed)
  if (!match) return null
  return {
    major: Number(match[1]),
    minor: Number(match[2]),
    patch: Number(match[3]),
    prerelease: match[4] ?? "",
  }
}

export function compareSemver(a: string, b: string): number | null {
  const pa = parseSemver(a)
  const pb = parseSemver(b)
  if (!pa || !pb) return null
  if (pa.major !== pb.major) return pa.major < pb.major ? -1 : 1
  if (pa.minor !== pb.minor) return pa.minor < pb.minor ? -1 : 1
  if (pa.patch !== pb.patch) return pa.patch < pb.patch ? -1 : 1
  if (pa.prerelease === pb.prerelease) return 0
  if (!pa.prerelease) return 1
  if (!pb.prerelease) return -1
  return pa.prerelease < pb.prerelease ? -1 : 1
}

export const MIN_SELF_REPO_UPGRADE_VERSION = "v0.2.0"

export function isAgentUpgradeAvailable(
  currentVersion?: string,
  latestVersion?: string
): boolean {
  if (!currentVersion || !latestVersion) return false
  const cmp = compareSemver(currentVersion, latestVersion)
  return cmp !== null && cmp < 0
}

export function resolveUpgradeTargetVersion(
  selectedVersion?: string,
  latestReleaseTag?: string,
  platformReleaseTag?: string
): string | undefined {
  for (const candidate of [
    selectedVersion,
    latestReleaseTag,
    platformReleaseTag,
  ]) {
    const trimmed = candidate?.trim()
    if (trimmed && parseSemver(trimmed)) return trimmed
  }
  return undefined
}

export function isBatchUpgradeCandidate(
  currentVersion?: string,
  targetVersion?: string,
  minExclusiveVersion = MIN_SELF_REPO_UPGRADE_VERSION
): boolean {
  if (!currentVersion || !targetVersion) return false
  const minCmp = compareSemver(currentVersion, minExclusiveVersion)
  const targetCmp = compareSemver(currentVersion, targetVersion)
  return minCmp !== null && minCmp > 0 && targetCmp !== null && targetCmp < 0
}

export function isLegacyRepoVersion(
  currentVersion?: string,
  maxInclusiveVersion = MIN_SELF_REPO_UPGRADE_VERSION
): boolean {
  if (!currentVersion) return false
  const cmp = compareSemver(currentVersion, maxInclusiveVersion)
  return cmp !== null && cmp <= 0
}

export function isSameSemverVersion(
  currentVersion?: string,
  targetVersion?: string
): boolean {
  if (!currentVersion || !targetVersion) return false
  const cmp = compareSemver(currentVersion, targetVersion)
  return cmp !== null && cmp === 0
}

export function isUpgradeTargetOutdated(
  targetVersion?: string,
  latestVersion?: string
): boolean {
  if (!targetVersion || !latestVersion) return false
  const cmp = compareSemver(targetVersion, latestVersion)
  return cmp !== null && cmp < 0
}

export function isUpgradeAlreadySatisfied(
  currentVersion?: string,
  targetVersion?: string
): boolean {
  if (!currentVersion || !targetVersion) return false
  const cmp = compareSemver(currentVersion, targetVersion)
  return cmp !== null && cmp >= 0
}

export function formatUpgradePhaseLabel(
  phaseLabel: string,
  targetVersion?: string,
  percent?: number,
  showPercent = false
): string {
  const parts = [phaseLabel]
  const trimmedTarget = targetVersion?.trim()
  if (trimmedTarget) parts.push(trimmedTarget)
  if (showPercent && typeof percent === "number" && percent >= 0) {
    parts.push(`${Math.min(100, Math.max(0, percent))}%`)
  }
  return parts.join(" ")
}
