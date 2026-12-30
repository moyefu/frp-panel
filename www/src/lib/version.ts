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

const NUMERIC_IDENTIFIER_RE = /^\d+$/

function comparePrerelease(a: string, b: string): number {
  if (a === b) return 0
  if (!a) return 1
  if (!b) return -1
  const partsA = a.split(".")
  const partsB = b.split(".")
  const len = Math.min(partsA.length, partsB.length)
  for (let i = 0; i < len; i++) {
    const idA = partsA[i]
    const idB = partsB[i]
    if (idA === idB) continue
    const numA = NUMERIC_IDENTIFIER_RE.test(idA)
    const numB = NUMERIC_IDENTIFIER_RE.test(idB)
    if (numA && numB) {
      return Number(idA) < Number(idB) ? -1 : 1
    }
    if (numA !== numB) {
      return numA ? -1 : 1
    }
    return idA < idB ? -1 : 1
  }
  if (partsA.length === partsB.length) return 0
  return partsA.length < partsB.length ? -1 : 1
}

export function compareSemver(a: string, b: string): number | null {
  const pa = parseSemver(a)
  const pb = parseSemver(b)
  if (!pa || !pb) return null
  if (pa.major !== pb.major) return pa.major < pb.major ? -1 : 1
  if (pa.minor !== pb.minor) return pa.minor < pb.minor ? -1 : 1
  if (pa.patch !== pb.patch) return pa.patch < pb.patch ? -1 : 1
  return comparePrerelease(pa.prerelease, pb.prerelease)
}

export const MAX_VISIBLE_PRERELEASES = 5

const PRERELEASE_KEYWORD_RE = /(?:alpha|beta|rc)/i

export function isPrereleaseTagName(tag?: string): boolean {
  const trimmed = tag?.trim()
  if (!trimmed) return false
  const parsed = parseSemver(trimmed)
  if (parsed) return parsed.prerelease !== ""
  return PRERELEASE_KEYWORD_RE.test(trimmed)
}

export type ReleaseOptionEntry = {
  tag_name: string
  prerelease: boolean
  published_at?: string
}

function comparePublishedDesc(a: ReleaseOptionEntry, b: ReleaseOptionEntry): number {
  const pa = a.published_at ?? ""
  const pb = b.published_at ?? ""
  if (pa === pb) return 0
  return pa > pb ? -1 : 1
}

function compareReleasesDesc(a: ReleaseOptionEntry, b: ReleaseOptionEntry): number {
  const pa = parseSemver(a.tag_name)
  const pb = parseSemver(b.tag_name)
  if (pa && pb) {
    const cmp = compareSemver(a.tag_name, b.tag_name)
    if (cmp !== null && cmp !== 0) return -cmp
    return comparePublishedDesc(a, b)
  }
  if (pa !== null) return -1
  if (pb !== null) return 1
  return comparePublishedDesc(a, b)
}

export function partitionUpgradeReleases<T extends ReleaseOptionEntry>(
  releases: readonly T[],
  options: {
    latestReleaseTag?: string
    includePrereleases: boolean
    maxPrereleases?: number
  }
): {
  stable: T[]
  prereleases: T[]
  availablePrereleaseCount: number
} {
  const seen = new Set<string>()
  const stable: T[] = []
  const rawPrereleases: T[] = []

  for (const rel of releases) {
    const tag = rel.tag_name.trim()
    if (!tag || seen.has(tag)) continue
    seen.add(tag)
    if (rel.prerelease || isPrereleaseTagName(tag)) {
      rawPrereleases.push(rel)
    } else {
      stable.push(rel)
    }
  }

  stable.sort(compareReleasesDesc)

  const latestStableTag =
    options.latestReleaseTag?.trim() ||
    stable.find((rel) => parseSemver(rel.tag_name) !== null)?.tag_name.trim()
  const latestStableParsed = latestStableTag ? parseSemver(latestStableTag) : null
  const latestStablePublishedAt =
    stable.find((rel) => rel.tag_name.trim() === latestStableTag)?.published_at ??
    stable[0]?.published_at ??
    ""

  const eligiblePrereleases = rawPrereleases.filter((rel) => {
    const tag = rel.tag_name.trim()
    if (parseSemver(tag) && latestStableParsed && latestStableTag) {
      const cmp = compareSemver(tag, latestStableTag)
      return cmp !== null && cmp > 0
    }
    if (latestStablePublishedAt) {
      const pub = rel.published_at ?? ""
      return pub !== "" && pub > latestStablePublishedAt
    }
    return true
  })

  eligiblePrereleases.sort(compareReleasesDesc)
  const cap = options.maxPrereleases ?? MAX_VISIBLE_PRERELEASES
  const capped = eligiblePrereleases.slice(0, Math.max(0, cap))

  return {
    stable,
    prereleases: options.includePrereleases ? capped : [],
    availablePrereleaseCount: capped.length,
  }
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

export function isAgentUpgradeIgnored(
  ignoredVersion?: string,
  latestVersion?: string
): boolean {
  const ignored = ignoredVersion?.trim()
  const latest = latestVersion?.trim()
  if (!ignored || !latest) return false
  if (ignored === latest) return true
  const cmp = compareSemver(latest, ignored)
  return cmp !== null && cmp <= 0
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
