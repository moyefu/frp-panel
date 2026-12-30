import type { TFunction } from "i18next"
import type { AgentRuntimeEnv } from "./api/agent"

export type OSIconKind =
  | "windows"
  | "macos"
  | "ubuntu"
  | "debian"
  | "alpine"
  | "arch"
  | "linux"
  | "unknown"

export function getOSIconKind(env: AgentRuntimeEnv | undefined): OSIconKind {
  if (!env) return "unknown"
  const os = env.os?.trim().toLowerCase() ?? ""
  const hint = `${env.os_name ?? ""} ${env.os_pretty ?? ""}`.toLowerCase()
  if (os === "windows" || hint.includes("windows")) return "windows"
  if (os === "darwin" || hint.includes("macos") || hint.includes("darwin")) {
    return "macos"
  }
  if (hint.includes("ubuntu")) return "ubuntu"
  if (hint.includes("debian")) return "debian"
  if (hint.includes("alpine")) return "alpine"
  if (hint.includes("arch")) return "arch"
  if (
    os === "linux" ||
    hint.includes("kali") ||
    hint.includes("centos") ||
    hint.includes("rocky") ||
    hint.includes("alma") ||
    hint.includes("fedora") ||
    hint.includes("rhel") ||
    hint.includes("suse") ||
    hint.includes("linux")
  ) {
    return "linux"
  }
  return "unknown"
}

export function getOSLabel(
  env: AgentRuntimeEnv | undefined
): string | undefined {
  if (!env) return undefined
  const pretty = env.os_pretty?.trim()
  if (pretty) return pretty
  const combined = [env.os_name?.trim(), env.os_version?.trim()]
    .filter(Boolean)
    .join(" ")
  if (combined) return combined
  switch (env.os?.trim().toLowerCase()) {
    case "windows":
      return "Windows"
    case "darwin":
      return "macOS"
    case "linux":
      return "Linux"
    default:
      return env.os?.trim() || undefined
  }
}

export function getOSPlatformDetail(
  env: AgentRuntimeEnv | undefined,
  fallbackPlatform?: string
): string | undefined {
  const osLabel = getOSLabel(env)
  const archPlatform =
    fallbackPlatform?.trim() ||
    (env?.os && env?.arch ? `${env.os}/${env.arch}` : "")
  if (osLabel && archPlatform) return `${osLabel} (${archPlatform})`
  return osLabel || archPlatform || undefined
}

export function getContainerLabel(
  env: AgentRuntimeEnv | undefined,
  t: TFunction
): string | undefined {
  if (!env?.is_container) return undefined
  switch (env.container_runtime?.toLowerCase()) {
    case "docker":
      return t("agent.runtime.docker")
    case "podman":
      return t("agent.runtime.podman")
    case "kubernetes":
      return t("agent.runtime.kubernetes")
    default:
      return t("agent.runtime.container")
  }
}

export function getRuntimeSummary(
  env: AgentRuntimeEnv,
  t: TFunction
): string {
  if (env.launch_mode === "direct") {
    if (env.is_container) {
      const label = getContainerLabel(env, t) ?? t("agent.runtime.container")
      return `${label} · ${t("agent.runtime.directProcess")}`
    }
    return t("agent.runtime.directProcess")
  }
  if (env.is_container) {
    const label = getContainerLabel(env, t) ?? t("agent.runtime.container")
    if (env.has_service_manager && env.service_manager) {
      return `${label} (${env.service_manager})`
    }
    return t("agent.runtime.containerLabel", { runtime: label })
  }
  if (env.has_service_manager && env.service_manager) {
    return t("agent.runtime.hostWithService", { manager: env.service_manager })
  }
  return t("agent.runtime.hostNoService")
}
