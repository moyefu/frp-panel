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

export function isAgentUpgradeAvailable(
  currentVersion?: string,
  latestVersion?: string
): boolean {
  if (!currentVersion || !latestVersion) return false
  const cmp = compareSemver(currentVersion, latestVersion)
  return cmp !== null && cmp < 0
}
