import type { TFunction } from "i18next"
import type { AgentRuntimeEnv } from "./api/agent"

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
