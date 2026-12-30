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

export type AgentBinaryType = "agent" | "agent-lite" | "full"

export function agentReleaseURL(
  system: AgentDeploySettings["system"],
  architecture: AgentDeploySettings["architecture"],
  version = "latest",
  githubProxy = "",
  binaryType: AgentBinaryType = "agent"
) {
  version = version.trim() || "latest"
  const release =
    version === "latest"
      ? "latest/download"
      : `download/${encodeURIComponent(version)}`
  const prefix =
    binaryType === "full"
      ? "frp-panel"
      : binaryType === "agent-lite" && system === "linux"
        ? "frp-panel-agent-lite"
        : "frp-panel-agent"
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

export type AgentScriptMode = "run" | "install" | "join-install"

export type AgentScriptInput = {
  mode: AgentScriptMode
  settings: AgentDeploySettings
  releaseTag?: string
  githubProxy?: string
  customDownloadUrl?: string
  binaryType?: AgentBinaryType
} & (
  | {
      agentId: string
      secret: string
      joinToken?: never
      name?: never
      ephemeral?: never
    }
  | {
      joinToken: string
      agentId?: never
      secret?: never
      name?: string
      ephemeral?: boolean
    }
)

export function agentInstallScriptURL(apiUrl: string, windows: boolean): string {
  const base = new URL(apiUrl).href.replace(/\/+$/, "")
  return `${base}/scripts/${windows ? "agent-install.ps1" : "agent-install.sh"}`
}

function isValidOptionalHTTPURL(raw: string): boolean {
  try {
    const parsed = new URL(raw)
    return (
      (parsed.protocol === "http:" || parsed.protocol === "https:") &&
      !!parsed.hostname &&
      !parsed.username &&
      !parsed.password &&
      !parsed.hash
    )
  } catch {
    return false
  }
}

// buildAgentScriptCommand 生成调用 Master 内置安装脚本的单行命令（脚本自动识别 OS/架构）。
export function buildAgentScriptCommand(
  input: AgentScriptInput
): AgentDeployCommandResult {
  const { settings, mode } = input
  const customUrl = input.customDownloadUrl?.trim() ?? ""
  const checked = buildAgentDeployCommand({
    ...(input.joinToken !== undefined
      ? {
          joinToken: input.joinToken,
          name: input.name,
          ephemeral: input.ephemeral,
        }
      : { agentId: input.agentId, secret: input.secret }),
    settings: {
      ...settings,
      method: "run",
      binaryUrl: "",
      binaryPath: settings.binaryPath || "./frp-panel",
    },
  })
  if (checked.kind === "invalid") {
    const issues = { ...checked.issues }
    delete issues.binaryPath
    if (customUrl && !isValidOptionalHTTPURL(customUrl)) {
      issues.binaryUrl = "invalid"
    }
    if (Object.keys(issues).length) return { kind: "invalid", issues }
  } else if (customUrl && !isValidOptionalHTTPURL(customUrl)) {
    return { kind: "invalid", issues: { binaryUrl: "invalid" } }
  }

  const windows = settings.system === "windows"
  const quote = (value: string) => quoteAgentShellArg(value, windows)
  const scriptUrl = agentInstallScriptURL(settings.apiUrl, windows)
  const tag = input.releaseTag?.trim() || "latest"
  const proxy = normalizeGithubProxyUrl(input.githubProxy)
  const binaryType = input.binaryType ?? "agent"

  function command(credential: string) {
    const agentArgs = [
      "agent",
      ...(input.joinToken !== undefined
        ? [
            "--join-token",
            quote(credential),
            ...(input.name ? ["--name", quote(input.name)] : []),
            ...(input.ephemeral ? ["--ephemeral"] : []),
          ]
        : ["--id", quote(input.agentId!), "--secret", quote(credential)]),
      ...agentConnectionArgs(settings, quote),
    ]

    if (windows) {
      const scriptArgs = [
        "-Mode",
        quote(mode),
        ...(customUrl
          ? ["-DownloadUrl", quote(customUrl)]
          : [
              ...(tag ? ["-Version", quote(tag)] : []),
              ...(proxy ? ["-GithubProxy", quote(proxy)] : []),
              ...(binaryType === "full" ? ["-BinaryType", "'full'"] : []),
            ]),
        ...(settings.tlsSkipVerify ? ["-Insecure"] : []),
        "--",
        ...agentArgs,
      ]
      return `& ([scriptblock]::Create((Invoke-WebRequest -Uri ${quote(scriptUrl)} -UseBasicParsing).Content)) ${scriptArgs.join(" ")}`
    }

    const scriptArgs = [
      "--mode",
      quote(mode),
      ...(customUrl
        ? ["--download-url", quote(customUrl)]
        : [
            ...(tag ? ["--version", quote(tag)] : []),
            ...(proxy ? ["--github-proxy", quote(proxy)] : []),
            ...(binaryType !== "agent"
              ? ["--binary-type", quote(binaryType)]
              : []),
          ]),
      ...(settings.tlsSkipVerify ? ["--insecure"] : []),
      "--",
      ...agentArgs,
    ]
    return `curl -fsSL ${settings.tlsSkipVerify ? "-k " : ""}${quote(scriptUrl)} | sh -s -- ${scriptArgs.join(" ")}`
  }

  return {
    kind: "ready",
    command: command(input.joinToken ?? input.secret!),
    maskedCommand: command("••••••••"),
  }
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

    // 2. Unix 安装到固定路径，root 环境免 sudo（兼容 iStoreOS/OpenWrt），凭据由 CLI 写入服务配置。
    const installBody = [
      'if [ "$(id -u)" -eq 0 ]; then S=""; else S="sudo"; fi',
      "$S mkdir -p /usr/local/bin",
      '$S curl -fSL "$1" -o /usr/local/bin/frp-panel.new',
      "$S chmod 755 /usr/local/bin/frp-panel.new",
      "$S mv -f /usr/local/bin/frp-panel.new /usr/local/bin/frp-panel",
      "shift",
      '$S /usr/local/bin/frp-panel install "$@"',
      "$S /usr/local/bin/frp-panel start agent",
    ].join(" && ")
    return [
      platformCheck,
      `sh -c '${installBody}' _ ${quote(settings.binaryUrl)} ${args}`,
    ].join(" && \\\n")
  }
  return {
    kind: "ready",
    command: command(secret),
    maskedCommand: command("••••••••"),
  }
}
