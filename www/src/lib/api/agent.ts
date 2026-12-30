import { request, requestJSON } from "./request"
import type { RequestOptions } from "./request"
import {
  CreateAgentRequest,
  CreateAgentResponse,
  DeleteAgentRequest,
  DeleteAgentResponse,
  GetAgentCertRequest,
  GetAgentCertResponse,
  GetAgentMetricsResponse,
  GetAgentRequest,
  GetAgentResponse,
  GetAgentStatusResponse,
  InstallAgentWorkerdRequest,
  ListAgentsRequest,
  ListAgentsResponse,
  StartAgentRequest,
  StartAgentResponse,
  StopAgentRequest,
  StopAgentResponse,
  UpgradeAgentRequest,
} from "../pb/api_agent"
import { CommonResponse } from "../pb/common"
import { AgentInfo } from "../pb/types_agent"

export function getAgentCert(
  req: GetAgentCertRequest,
  options?: RequestOptions
): Promise<GetAgentCertResponse> {
  return request(
    "/api/v2/agent/cert",
    "POST",
    GetAgentCertRequest,
    GetAgentCertResponse,
    req,
    options
  )
}

export function createAgent(
  req: CreateAgentRequest,
  options?: RequestOptions
): Promise<CreateAgentResponse> {
  return request(
    "/api/v2/agent/create",
    "POST",
    CreateAgentRequest,
    CreateAgentResponse,
    req,
    options
  )
}

export function deleteAgent(
  req: DeleteAgentRequest,
  options?: RequestOptions
): Promise<DeleteAgentResponse> {
  return request(
    "/api/v2/agent/delete",
    "POST",
    DeleteAgentRequest,
    DeleteAgentResponse,
    req,
    options
  )
}

export function getAgentStatus(
  req: GetAgentRequest,
  options?: RequestOptions
): Promise<GetAgentStatusResponse> {
  return request(
    "/api/v2/agent/status",
    "POST",
    GetAgentRequest,
    GetAgentStatusResponse,
    req,
    options
  )
}

export function getAgent(
  req: GetAgentRequest,
  options?: RequestOptions
): Promise<GetAgentResponse> {
  return request(
    "/api/v2/agent/get",
    "POST",
    GetAgentRequest,
    GetAgentResponse,
    req,
    options
  )
}

// getAgentMetrics 读取当前账户指定节点的资源样本窗口。
export function getAgentMetrics(
  req: GetAgentRequest,
  options?: RequestOptions
): Promise<GetAgentMetricsResponse> {
  return request(
    "/api/v2/agent/metrics",
    "POST",
    GetAgentRequest,
    GetAgentMetricsResponse,
    req,
    options
  )
}

export function listAgents(
  req: ListAgentsRequest,
  options?: RequestOptions
): Promise<ListAgentsResponse> {
  return request(
    "/api/v2/agent/list",
    "POST",
    ListAgentsRequest,
    ListAgentsResponse,
    req,
    options
  )
}

export function startAgent(
  req: StartAgentRequest,
  options?: RequestOptions
): Promise<StartAgentResponse> {
  return request(
    "/api/v2/agent/start",
    "POST",
    StartAgentRequest,
    StartAgentResponse,
    req,
    options
  )
}

export type AgentUpgradeBinaryType = "auto" | "agent" | "agent-lite" | "full"

export function upgradeAgent(
  req: UpgradeAgentRequest,
  options?: RequestOptions & { binaryType?: AgentUpgradeBinaryType }
): Promise<CommonResponse> {
  const { binaryType, ...requestOptions } = options ?? {}
  const path =
    binaryType === "agent" ||
    binaryType === "agent-lite" ||
    binaryType === "full"
      ? `/api/v2/agent/upgrade?binary_type=${binaryType}`
      : "/api/v2/agent/upgrade"
  return request(
    path,
    "POST",
    UpgradeAgentRequest,
    CommonResponse,
    req,
    requestOptions
  )
}

export type AgentUpgradePhase =
  | "dispatched"
  | "starting"
  | "downloading"
  | "staging"
  | "verifying"
  | "replacing"
  | "restarting"
  | "succeeded"
  | "failed"

export type AgentUpgradeProgress = {
  agent_id: string
  phase: AgentUpgradePhase
  previous_version?: string
  target_version?: string
  current_version?: string
  download_url?: string
  downloaded_bytes?: number
  total_bytes?: number
  speed_bytes_per_sec?: number
  percent: number
  message?: string
  error?: string
  started_at_ms?: number
  updated_at_ms?: number
  finished_at_ms?: number
}

export type AgentRuntimeEnv = {
  os: string
  arch: string
  binary_type?: "full" | "agent" | "agent-lite" | string
  os_name?: string
  os_version?: string
  os_pretty?: string
  is_container: boolean
  container_runtime?: string
  has_service_manager: boolean
  service_manager?: string
  has_wireguard?: boolean
  wireguard_path?: string
  has_workerd?: boolean
  workerd_path?: string
  executable_path?: string
  pid?: number
  managed_by_service?: boolean
  launch_mode?: "service" | "direct" | "container" | string
}

export type InstallAgentWireGuardResult = {
  already_installed?: boolean
  executable_path?: string
  runtime_env?: AgentRuntimeEnv
}

export type AgentInstallComponent = "workerd" | "wireguard"

export type AgentInstallPhase =
  | "dispatched"
  | "starting"
  | "downloading"
  | "extracting"
  | "installing"
  | "verifying"
  | "succeeded"
  | "failed"

export type AgentInstallProgress = {
  agent_id: string
  component: AgentInstallComponent
  phase: AgentInstallPhase
  download_url?: string
  downloaded_bytes?: number
  total_bytes?: number
  speed_bytes_per_sec?: number
  percent: number
  executable_path?: string
  message?: string
  error?: string
  started_at_ms?: number
  updated_at_ms?: number
  finished_at_ms?: number
}

const ACTIVE_INSTALL_PHASES = new Set<AgentInstallPhase>([
  "dispatched",
  "starting",
  "downloading",
  "extracting",
  "installing",
  "verifying",
])

export function isActiveInstallProgress(p?: AgentInstallProgress): boolean {
  return !!p && ACTIVE_INSTALL_PHASES.has(p.phase)
}

export type AgentUpgradeStatusPayload = {
  items: Record<string, AgentUpgradeProgress>
  runtimeEnvs: Record<string, AgentRuntimeEnv>
  installs: Record<
    string,
    Partial<Record<AgentInstallComponent, AgentInstallProgress>>
  >
  ignoredVersions: Record<string, string>
}

export type GithubReleaseInfo = {
  tag_name: string
  name: string
  prerelease: boolean
  published_at?: string
  html_url?: string
}

export type AgentReleasesResponse = {
  repo: string
  latest_version: string
  fetched_at_ms: number
  cached: boolean
  source: string
  releases: GithubReleaseInfo[]
}

export async function getAgentUpgradeStatus(
  agentIds: string[],
  options?: RequestOptions
): Promise<AgentUpgradeStatusPayload> {
  const unique = [...new Set(agentIds.filter(Boolean))].slice(0, 100)
  if (!unique.length)
    return { items: {}, runtimeEnvs: {}, installs: {}, ignoredVersions: {} }
  const body = await requestJSON<{
    items?: Record<string, AgentUpgradeProgress>
    runtime_envs?: Record<string, AgentRuntimeEnv>
    installs?: Record<
      string,
      Partial<Record<AgentInstallComponent, AgentInstallProgress>>
    >
    ignored_versions?: Record<string, string>
  }>("/api/v2/agent/upgrade/status", "POST", { agent_ids: unique }, options)
  return {
    items: body.items ?? {},
    runtimeEnvs: body.runtime_envs ?? {},
    installs: body.installs ?? {},
    ignoredVersions: body.ignored_versions ?? {},
  }
}

export function setAgentUpgradeIgnore(
  agentId: string,
  version: string,
  options?: RequestOptions
): Promise<{ agent_id: string; ignored_version: string }> {
  return requestJSON<{ agent_id: string; ignored_version: string }>(
    "/api/v2/agent/upgrade/ignore",
    "POST",
    { agent_id: agentId, version },
    options
  )
}

export function getAgentReleases(
  refresh = false,
  options?: RequestOptions
): Promise<AgentReleasesResponse> {
  const path = refresh
    ? "/api/v2/agent/releases?refresh=1"
    : "/api/v2/agent/releases"
  return requestJSON<AgentReleasesResponse>(path, "GET", undefined, options)
}

export function installAgentWorkerd(
  req: InstallAgentWorkerdRequest,
  options?: RequestOptions
): Promise<CommonResponse> {
  return request(
    "/api/v2/agent/install_workerd",
    "POST",
    InstallAgentWorkerdRequest,
    CommonResponse,
    req,
    options
  )
}

export function installAgentWireGuard(
  req: {
    agent_id: string
    download_url?: string
    http_proxy?: string
  },
  options?: RequestOptions
): Promise<InstallAgentWireGuardResult> {
  return requestJSON<InstallAgentWireGuardResult>(
    "/api/v2/agent/install_wireguard",
    "POST",
    req,
    options
  )
}

export function stopAgent(
  req: StopAgentRequest,
  options?: RequestOptions
): Promise<StopAgentResponse> {
  return request(
    "/api/v2/agent/stop",
    "POST",
    StopAgentRequest,
    StopAgentResponse,
    req,
    options
  )
}

export function updateAgent(
  req: AgentInfo,
  options?: RequestOptions
): Promise<GetAgentResponse> {
  return request(
    "/api/v2/agent/update",
    "POST",
    AgentInfo,
    GetAgentResponse,
    req,
    options
  )
}

export type AgentLogOptions = {
  packages?: string[]
  token?: string
  before?: string
  limit?: number
  follow?: boolean
}
export type AgentPTYOptions = {
  width?: number
  height?: number
  token?: string
}
export type AgentTunnelOptions = {
  net?: string
  host: string
  port: number
  token?: string
}

function agentStreamURL(
  agentID: string,
  endpoint: string,
  options: Record<string, string | number | undefined>,
  websocket = false
): URL {
  const url = new URL(
    `/api/v2/agent/${encodeURIComponent(agentID)}/${endpoint}`,
    window.location.origin
  )
  if (websocket) url.protocol = url.protocol === "https:" ? "wss:" : "ws:"
  for (const [name, value] of Object.entries(options))
    if (value !== undefined) url.searchParams.set(name, String(value))
  return url
}
export function getAgentLogURL(
  agentID: string,
  options: AgentLogOptions = {}
): URL {
  return agentStreamURL(
    agentID,
    "log",
    {
      pkgs: options.packages?.join(","),
      token: options.token,
      before: options.before,
      limit: options.limit,
      follow: options.follow === undefined ? undefined : String(options.follow),
    },
    true
  )
}
export function getAgentPTYURL(
  agentID: string,
  options: AgentPTYOptions = {}
): URL {
  return agentStreamURL(agentID, "pty", options, true)
}
export function getAgentTunnelURL(
  agentID: string,
  options: AgentTunnelOptions
): URL {
  return agentStreamURL(agentID, "tunnel/dial", options, true)
}
