import {
  agentConnectionArgs,
  buildAgentDeployCommand,
  buildAgentPlatformCheck,
  quoteAgentShellArg,
  resolveAgentRPCURL,
} from "./agent-deploy"
import type {
  AgentDeploySettings,
  AgentDeployCommandResult,
} from "./agent-deploy"

type AgentInstallInput = {
  agentId: string
  secret: string
  settings: AgentDeploySettings
}

export const GITHUB_REPO = "moyefu/frp-panel"
export const DEFAULT_DOCKER_IMAGE_REPO = "ghcr.io/moyefu/frp-panel"
export const GITHUB_PROXY_DIRECT = "direct"
export const GITHUB_PROXY_CUSTOM = "custom"
export const GITHUB_PROXY_PRESETS = [
  { url: "https://githubdown.moyefu.cn/", label: "https://githubdown.moyefu.cn/" },
  { url: "https://ghfast.top/", label: "https://ghfast.top/" },
  { url: "https://gh-proxy.com/", label: "https://gh-proxy.com/" },
  { url: "https://ghproxy.net/", label: "https://ghproxy.net/" },
] as const

export function normalizeGithubProxyUrl(url?: string): string {
  const trimmed = url?.trim() ?? ""
  if (!trimmed) return ""
  return `${trimmed.replace(/\/+$/, "")}/`
}

export function matchGithubProxyPreset(url?: string): string {
  const normalized = normalizeGithubProxyUrl(url)
  if (!normalized) return GITHUB_PROXY_DIRECT
  const matched = GITHUB_PROXY_PRESETS.find((preset) => preset.url === normalized)
  return matched ? matched.url : GITHUB_PROXY_CUSTOM
}

export function agentDockerImage(version?: string): string {
  const trimmed = version?.trim() ?? ""
  const tag = !trimmed || trimmed === "alpha" ? "latest" : trimmed
  return `${DEFAULT_DOCKER_IMAGE_REPO}:${tag}`
}

export function resolveAgentReleaseTag(platformTag?: string, draft?: string) {
  return draft?.trim() || platformTag || "latest"
}

export function agentReleaseURL(
  system: AgentDeploySettings["system"],
  architecture: AgentDeploySettings["architecture"],
  version = "latest",
  githubProxy = "",
  binaryType: "agent" | "full" = "agent"
) {
  version = version.trim() || "latest"
  const release =
    version === "latest"
      ? "latest/download"
      : `download/${encodeURIComponent(version)}`
  const prefix = binaryType === "full" ? "frp-panel" : "frp-panel-agent"
  const url = `https://github.com/${GITHUB_REPO}/releases/${release}/${prefix}-${system}-${architecture}${system === "windows" ? ".exe" : ""}`
  const proxy = normalizeGithubProxyUrl(githubProxy)
  return proxy ? proxy + url : url
}

export function buildAgentEnvFile({
  agentId,
  secret,
  settings,
}: AgentInstallInput) {
  const quote = (value: string) =>
    '"' +
    value
      .replaceAll("\\", "\\\\")
      .replaceAll('"', '\\"')
      .replaceAll("$", "\\$")
      .replaceAll("\n", "\\n")
      .replaceAll("\r", "\\r") +
    '"'
  return [
    `AGENT_ID=${quote(agentId)}`,
    `AGENT_SECRET=${quote(secret)}`,
    `AGENT_API_URL=${quote(new URL(settings.apiUrl).href.replace(/\/+$/, ""))}`,
    `AGENT_RPC_URL=${quote(resolveAgentRPCURL(settings.rpcUrl))}`,
    `AGENT_TLS_RPC=${settings.tlsRPC}`,
    `AGENT_TLS_INSECURE_SKIP_VERIFY=${settings.tlsSkipVerify}`,
    "",
  ].join("\n")
}

export function buildAgentInstallCommand(
  input: AgentInstallInput
): AgentDeployCommandResult {
  const { agentId, secret, settings } = input
  const checked = buildAgentDeployCommand({
    ...input,
    settings: { ...settings, method: "binary" },
  })
  if (checked.kind === "invalid") return checked
  const windows = settings.system === "windows"
  const quote = (value: string) => quoteAgentShellArg(value, windows)

  function command(credential: string) {
    const args = [
      "agent",
      "--id",
      quote(agentId),
      "--secret",
      quote(credential),
      ...agentConnectionArgs(settings, quote),
    ].join(" ")

    const platformCheck = buildAgentPlatformCheck(
      settings.system,
      settings.architecture
    )
    // 1. Windows 下载成功后停止旧进程，再替换二进制。
    if (windows) {
      return [
        platformCheck,
        "$frppInstallDir = Join-Path $env:ProgramData 'frpp-agent-v02'",
        "New-Item -ItemType Directory -Force -Path $frppInstallDir -ErrorAction Stop | Out-Null",
        "icacls $frppInstallDir /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' | Out-Null",
        "if ($LASTEXITCODE -ne 0) { throw 'Cannot protect Agent installation' }",
        "$frppBinary = Join-Path $frppInstallDir 'frp-panel.exe'",
        `Invoke-WebRequest -Uri ${quote(settings.binaryUrl)} -OutFile "$frppBinary.new" -ErrorAction Stop`,
        "if (Test-Path $frppBinary) { try { & $frppBinary stop agent } catch {} }",
        'Move-Item -LiteralPath "$frppBinary.new" -Destination $frppBinary -Force -ErrorAction Stop',
        `& $frppBinary install ${args}`,
        "if ($LASTEXITCODE -ne 0) { throw 'Installation failed' }",
        "& $frppBinary start agent",
        "if ($LASTEXITCODE -ne 0) { throw 'Start failed' }",
      ].join("\n")
    }

    // 2. Unix 安装到固定路径，凭据由 CLI 写入服务配置。
    return [
      platformCheck,
      "sudo mkdir -p /usr/local/bin",
      `sudo curl -fSL ${quote(settings.binaryUrl)} -o /usr/local/bin/frp-panel.new`,
      "sudo chmod 755 /usr/local/bin/frp-panel.new",
      "sudo mv -f /usr/local/bin/frp-panel.new /usr/local/bin/frp-panel",
      `sudo /usr/local/bin/frp-panel install ${args}`,
      "sudo /usr/local/bin/frp-panel start agent",
    ].join(" && \\\n")
  }
  return {
    kind: "ready",
    command: command(secret),
    maskedCommand: command("••••••••"),
  }
}
