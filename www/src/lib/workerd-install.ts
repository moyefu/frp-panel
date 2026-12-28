import { normalizeGithubProxyUrl } from "./agent-install"

export const DEFAULT_WORKERD_LINUX_AMD64_URL =
  "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-linux-64.gz"
export const DEFAULT_WORKERD_LINUX_ARM64_URL =
  "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-linux-arm64.gz"
export const DEFAULT_WORKERD_WINDOWS_AMD64_URL =
  "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-windows-64.gz"
export const DEFAULT_WORKERD_DARWIN_AMD64_URL =
  "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-darwin-64.gz"
export const DEFAULT_WORKERD_DARWIN_ARM64_URL =
  "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-darwin-arm64.gz"

const DIRECT_GITHUB_HOSTS = new Set([
  "github.com",
  "objects.githubusercontent.com",
  "raw.githubusercontent.com",
])

export type WorkerdOS = "linux" | "windows" | "darwin"
export type WorkerdArch = "amd64" | "arm64"

function normalizeOSToken(raw?: string): WorkerdOS | undefined {
  const token = raw?.trim().toLowerCase()
  if (!token) return undefined
  if (token === "linux") return "linux"
  if (token === "windows" || token === "win32" || token === "win") {
    return "windows"
  }
  if (token === "darwin" || token === "macos" || token === "osx") {
    return "darwin"
  }
  return undefined
}

function normalizeArchToken(raw?: string): WorkerdArch | undefined {
  const token = raw?.trim().toLowerCase()
  if (!token) return undefined
  if (token === "amd64" || token === "x86_64" || token === "x64") return "amd64"
  if (token === "arm64" || token === "aarch64") return "arm64"
  return undefined
}

export function detectWorkerdOS(
  runtimeOS?: string,
  platform?: string
): WorkerdOS | undefined {
  const fromRuntime = normalizeOSToken(runtimeOS)
  if (fromRuntime) return fromRuntime
  const plat = platform?.trim()
  if (!plat) return undefined
  const slashIndex = plat.indexOf("/")
  if (slashIndex <= 0) return normalizeOSToken(plat)
  return normalizeOSToken(plat.slice(0, slashIndex))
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

export function defaultWorkerdUrlForPlatform(
  os?: WorkerdOS,
  arch?: WorkerdArch
): string | undefined {
  if (!os || !arch) return undefined
  switch (`${os}/${arch}`) {
    case "linux/amd64":
      return DEFAULT_WORKERD_LINUX_AMD64_URL
    case "linux/arm64":
      return DEFAULT_WORKERD_LINUX_ARM64_URL
    case "windows/amd64":
      return DEFAULT_WORKERD_WINDOWS_AMD64_URL
    case "darwin/amd64":
      return DEFAULT_WORKERD_DARWIN_AMD64_URL
    case "darwin/arm64":
      return DEFAULT_WORKERD_DARWIN_ARM64_URL
    default:
      return undefined
  }
}

export function defaultWorkerdUrlForArch(
  arch?: WorkerdArch
): string | undefined {
  return defaultWorkerdUrlForPlatform("linux", arch)
}

export function resolveWorkerdInstallUrl({
  customUrl,
  useGithubProxy,
  githubProxy,
  os,
  arch,
}: {
  customUrl: string
  useGithubProxy: boolean
  githubProxy: string
  os?: WorkerdOS
  arch?: WorkerdArch
}): string {
  const trimmed = customUrl.trim()
  const base = trimmed || defaultWorkerdUrlForPlatform(os, arch) || ""
  if (!base) return ""
  if (useGithubProxy) {
    const proxy = normalizeGithubProxyUrl(githubProxy)
    if (proxy && isDirectGithubUrl(base)) {
      return `${proxy}${base}`
    }
  }
  return base
}
