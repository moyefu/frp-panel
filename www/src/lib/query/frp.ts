import { queryOptions } from "@tanstack/react-query"
import { getFRPClientRuntime } from "../api/frp/client"
import { getFRPTraffic } from "../api/frp/server"
import {
  GetFRPClientRuntimeRequest,
  GetFRPTrafficRequest,
} from "../pb/api_frp"
import type { AgentConnectionInfo } from "../pb/types_agent"

function frpRuntimeOptions(
  agentId: string,
  clientId: string,
  sessionId: string
) {
  return queryOptions({
    queryKey: ["frp", agentId, "client", "runtime", clientId, sessionId],
    queryFn: ({ signal }) =>
      getFRPClientRuntime(
        GetFRPClientRuntimeRequest.create({ frpClientId: clientId }),
        { signal }
      ),
    staleTime: 5000,
    refetchInterval: 5000,
    gcTime: 0,
  })
}

/** 节点详情查询的结果；运行报告只用到它的连接和是否已返回。 */
export type AgentDetailState = {
  data?: { agent?: { connection?: Pick<AgentConnectionInfo, "sessionId"> } }
  isPending: boolean
}

/**
 * 运行报告的 key 带节点当前连接的 sessionId：节点离线时为空，
 * 节点详情返回前不发查询。连接器、网关和服务共用这一条规则，key 才不会分叉。
 */
export function frpReportGate(
  agentId: string,
  agentDetail: AgentDetailState | undefined,
  enabled: boolean
) {
  return {
    sessionId: agentDetail?.data?.agent?.connection?.sessionId ?? "",
    enabled: enabled && !!agentId && !!agentDetail && !agentDetail.isPending,
  }
}

/** 连接器和它的服务读同一份运行报告：列表行、详情页和关系图挂载同一个 key，只发一次请求。 */
export function frpClientReportOptions(
  agentId: string,
  clientId: string,
  agentDetail: AgentDetailState | undefined,
  enabled: boolean
) {
  const gate = frpReportGate(agentId, agentDetail, enabled)
  return {
    ...frpRuntimeOptions(agentId, clientId, gate.sessionId),
    enabled: gate.enabled,
  }
}

/** 网关维度的流量历史：服务列表同一网关下的多行共用同一缓存 key。 */
export function frpServerTrafficOptions(
  serverId: string,
  startDay: string,
  endDay: string,
  enabled: boolean
) {
  const active = enabled && !!serverId
  return queryOptions({
    queryKey: ["frp", "traffic", "server", serverId, startDay, endDay],
    queryFn: ({ signal }) =>
      getFRPTraffic(
        GetFRPTrafficRequest.create({
          frpServerId: serverId,
          startDay,
          endDay,
          page: 1,
          pageSize: 1000,
        }),
        { signal }
      ),
    staleTime: 30_000,
    refetchInterval: active ? 60_000 : false,
    enabled: active,
  })
}

/** 单个服务的流量历史：详情页按 7 天或 30 天窗口查询。 */
export function serviceTrafficOptions(
  serverId: string,
  clientId: string,
  proxyId: string,
  startDay: string,
  endDay: string,
  enabled: boolean
) {
  const active = enabled && !!serverId && !!clientId && !!proxyId
  return queryOptions({
    queryKey: [
      "frp",
      "traffic",
      "service",
      serverId,
      clientId,
      proxyId,
      startDay,
      endDay,
    ],
    queryFn: ({ signal }) =>
      getFRPTraffic(
        GetFRPTrafficRequest.create({
          frpServerId: serverId,
          frpClientId: clientId,
          frpClientProxyId: proxyId,
          startDay,
          endDay,
          page: 1,
          pageSize: 1000,
        }),
        { signal }
      ),
    staleTime: 30_000,
    refetchInterval: active ? 60_000 : false,
    enabled: active,
  })
}
