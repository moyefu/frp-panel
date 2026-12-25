import { normalizeGithubProxyUrl } from "./agent-install"

export const DEFAULT_WORKERD_LINUX_AMD64_URL =
  "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-linux-64.gz"
export const DEFAULT_WORKERD_LINUX_ARM64_URL =
  "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-linux-arm64.gz"

const DIRECT_GITHUB_HOSTS = new Set([
  "github.com",
  "objects.githubusercontent.com",
  "raw.githubusercontent.com",
])

export type WorkerdArch = "amd64" | "arm64"

function normalizeArchToken(raw?: string): WorkerdArch | undefined {
  const token = raw?.trim().toLowerCase()
  if (!token) return undefined
  if (token === "amd64" || token === "x86_64" || token === "x64") return "amd64"
  if (token === "arm64" || token === "aarch64") return "arm64"
  return undefined
}

export function detectWorkerdArch(
  runtimeArch?: string,
  platform?: string
): WorkerdArch | undefined {
  const fromRuntime = normalizeArchToken(runtimeArch)
  if (fromRuntime) return fromRuntime
  const plat = platform?.trim()
  if (!plat) return undefined
  const parts = plat.split("/")
  return normalizeArchToken(parts[parts.length - 1])
}

export function isDirectGithubUrl(rawUrl: string): boolean {
  try {
    const parsed = new URL(rawUrl.trim())
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
      return false
    }
    return DIRECT_GITHUB_HOSTS.has(parsed.hostname.toLowerCase())
  } catch {
    return false
  }
}

export function defaultWorkerdUrlForArch(arch?: WorkerdArch): string | undefined {
  if (arch === "amd64") return DEFAULT_WORKERD_LINUX_AMD64_URL
  if (arch === "arm64") return DEFAULT_WORKERD_LINUX_ARM64_URL
  return undefined
}

export function resolveWorkerdInstallUrl({
  customUrl,
  useGithubProxy,
  githubProxy,
  arch,
}: {
  customUrl: string
  useGithubProxy: boolean
  githubProxy: string
  arch?: WorkerdArch
}): string {
  const trimmed = customUrl.trim()
  const base = trimmed || defaultWorkerdUrlForArch(arch) || ""
  if (!base) return ""
  if (useGithubProxy) {
    const proxy = normalizeGithubProxyUrl(githubProxy)
    if (proxy && isDirectGithubUrl(base)) {
      return `${proxy}${base}`
    }
  }
  return base
}
