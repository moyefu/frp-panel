import {
  GetOverviewTrafficResponse,
  GetPlatformInfoResponse,
  GetPlatformOverviewResponse,
} from "../pb/api_user"
import {
  RuntimeConfigResponse,
  UpdateRuntimeConfigRequest,
} from "../pb/api_runtime_config"
import type { OverviewRange } from "../platform-overview"
import type { AgentRuntimeEnv, AgentUpgradeProgress } from "./agent"
import { request, requestJSON } from "./request"
import type { RequestOptions } from "./request"

export type MasterUpgradeStatusPayload = {
  version: string
  git_commit?: string
  build_date?: string
  platform?: string
  runtime_env: AgentRuntimeEnv
  default_service_name: string
  progress?: AgentUpgradeProgress
}

export type UpgradeMasterRequest = {
  version?: string
  download_url?: string
  use_github_proxy?: boolean
  github_proxy?: string
  http_proxy?: string
  service_name?: string
  backup?: boolean
  restart_service?: boolean
}

export function getMasterUpgradeStatus(
  options?: RequestOptions
): Promise<MasterUpgradeStatusPayload> {
  return requestJSON<MasterUpgradeStatusPayload>(
    "/api/v2/platform/master/upgrade/status",
    "GET",
    undefined,
    options
  )
}

export function upgradeMaster(
  req: UpgradeMasterRequest,
  options?: RequestOptions
): Promise<{ progress?: AgentUpgradeProgress }> {
  return requestJSON<{ progress?: AgentUpgradeProgress }>(
    "/api/v2/platform/master/upgrade",
    "POST",
    req,
    options
  )
}

export function getPlatformInfo(
  options?: RequestOptions
): Promise<GetPlatformInfoResponse> {
  return request(
    "/api/v2/platform/baseinfo",
    "GET",
    undefined,
    GetPlatformInfoResponse,
    undefined,
    options
  )
}

// getRuntimeConfig 读取 Master 当前运行时配置。
export function getRuntimeConfig(options?: RequestOptions) {
  // 1. 获取已应用的来源 IP 请求头。
  return request(
    "/api/v2/platform/runtime-config",
    "GET",
    undefined,
    RuntimeConfigResponse,
    undefined,
    options
  )
}

// updateRuntimeConfig 保存并应用 Master 运行时配置。
export function updateRuntimeConfig(config: UpdateRuntimeConfigRequest) {
  // 1. 提交请求头优先级和下载标签。
  return request(
    "/api/v2/platform/runtime-config",
    "PUT",
    UpdateRuntimeConfigRequest,
    RuntimeConfigResponse,
    config
  )
}

// getOverviewTraffic 请求指定日期范围的流量概览。
export function getOverviewTraffic(
  range: OverviewRange,
  options?: RequestOptions
): Promise<GetOverviewTrafficResponse> {
  // 1. 编码日期参数并请求流量概览。
  const query = new URLSearchParams(range)
  return request(
    `/api/v2/platform/overview/traffic?${query}`,
    "GET",
    undefined,
    GetOverviewTrafficResponse,
    undefined,
    options
  )
}

// getPlatformOverview 请求当前运行快照。
export function getPlatformOverview(
  options?: RequestOptions
): Promise<GetPlatformOverviewResponse> {
  // 1. 请求当前账户的运行快照。
  return request(
    "/api/v2/platform/overview",
    "GET",
    undefined,
    GetPlatformOverviewResponse,
    undefined,
    options
  )
}
