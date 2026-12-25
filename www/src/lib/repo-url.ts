export function normalizeRepoUrl(raw: string): string {
  const input = raw.trim()
  if (!input) return ""

  // Handle SCP-style SSH remotes such as git@github.com:owner/repo.git
  const scpMatch = input.match(/^[^@/\s]+@([^:/\s]+):(.+)$/)
  if (scpMatch) {
    const [, host, rawPath] = scpMatch
    const path = rawPath.replace(/^\/+/, "").replace(/\.git$/i, "").replace(/\/+$/, "")
    if (!host || !path) return ""
    return `https://${host}/${path}`
  }

  let parsed: URL
  try {
    parsed = new URL(input)
  } catch {
    return ""
  }

  const protocol = parsed.protocol.toLowerCase()
  const cleanedPath = parsed.pathname.replace(/\.git$/i, "").replace(/\/+$/, "")
  if (!cleanedPath || cleanedPath === "/") return ""

  if (protocol === "ssh:" || protocol === "git+ssh:" || protocol === "git:") {
    const port = parsed.port === "22" ? "" : parsed.port
    const host = port ? `${parsed.hostname}:${port}` : parsed.hostname
    if (!host) return ""
    return `https://${host}${cleanedPath}`
  }
  if (protocol !== "https:" && protocol !== "http:") {
    return ""
  }

  parsed.username = ""
  parsed.password = ""
  parsed.search = ""
  parsed.hash = ""
  parsed.pathname = cleanedPath

  return parsed.toString().replace(/\/+$/, "")
}

export function resolveBuildRepoUrl(
  env: Record<string, string | undefined>,
  gitRemoteUrl?: string
): string {
  const explicit = env.VITE_GITHUB_REPO_URL || env.GITHUB_REPO_URL
  if (explicit) {
    const normalized = normalizeRepoUrl(explicit)
    if (normalized) return normalized
  }

  const repository = env.GITHUB_REPOSITORY?.trim()
  if (repository) {
    const serverUrl = (env.GITHUB_SERVER_URL?.trim() || "https://github.com").replace(/\/+$/, "")
    const normalized = normalizeRepoUrl(`${serverUrl}/${repository.replace(/^\/+/, "")}`)
    if (normalized) return normalized
  }

  if (gitRemoteUrl) {
    const normalized = normalizeRepoUrl(gitRemoteUrl)
    if (normalized) return normalized
  }

  return ""
}

export function formatRepoSlug(repoUrl: string): string {
  if (!repoUrl) return ""
  try {
    const parsed = new URL(repoUrl)
    return parsed.pathname.replace(/^\/+|\/+$/g, "") || repoUrl
  } catch {
    return repoUrl
  }
}
