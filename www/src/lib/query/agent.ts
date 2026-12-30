import { mutationOptions, queryOptions, useQuery } from "@tanstack/react-query"
import type { QueryClient } from "@tanstack/react-query"
import {
  createAgent,
  deleteAgent,
  getAgent,
  getAgentMetrics,
  getAgentReleases,
  getAgentStatus,
  getAgentUpgradeStatus,
  listAgents,
  setAgentUpgradeIgnore,
  startAgent,
  stopAgent,
  updateAgent,
} from "../api/agent"
import { ApiError } from "../api/request"
import {
  CreateAgentRequest,
  DeleteAgentRequest,
  GetAgentRequest,
  ListAgentsRequest,
  StartAgentRequest,
  StopAgentRequest,
} from "../pb/api_agent"
import { AgentInfo } from "../pb/types_agent"
import type { ListQuery } from "../list-query"
import { detailRefetchInterval } from "./client"
import { usePageVisible } from "./visibility"

export function agentListOptions(query: ListQuery) {
  return queryOptions({
    queryKey: ["agents", "list", query],
    queryFn: ({ signal }) =>
      listAgents(ListAgentsRequest.create({ ...query, includeHidden: false }), {
        signal,
      }),
    // 返回旧查询时重新加载；当前查询的多个调用仍共享请求。
    gcTime: 0,
  })
}

export function agentDetailOptions(agentId: string) {
  return queryOptions({
    queryKey: ["agents", agentId, "detail"],
    queryFn: async ({ signal }) => {
      const response = await getAgent(GetAgentRequest.create({ agentId }), {
        signal,
      })
      if (!response.agent)
        throw new ApiError("Missing node", {
          kind: "decode",
          localMessage: { key: "common.errors.emptyResponse" },
        })
      return response
    },
    staleTime: 5000,
    // 直接传函数会让 TanStack 把错误类型推成 unknown，这里保持默认的 Error。
    refetchInterval: (query) => detailRefetchInterval(query),
    // 详情包含 Secret，离开详情后不保留缓存。
    gcTime: 0,
  })
}

// agentMetricsOptions 在节点总览可见时读取并定期刷新样本窗口。
export function agentMetricsOptions(agentId: string, visible: boolean) {
  // 1. 使用节点查询根键，支持详情页统一刷新。
  const enabled = visible && !!agentId
  return queryOptions({
    queryKey: ["agents", agentId, "metrics"],
    queryFn: ({ signal }) =>
      getAgentMetrics(GetAgentRequest.create({ agentId }), { signal }),
    enabled,
    staleTime: 30_000,
    refetchInterval: enabled ? 30_000 : false,
  })
}

export function useGraphAgent(
  agentId: string | undefined,
  active: boolean,
  known?: AgentInfo
) {
  const visible = usePageVisible()
  const query = useQuery({
    ...agentDetailOptions(agentId ?? ""),
    enabled: active && visible && !!agentId && !known,
  })
  return {
    agent: known ?? query.data?.agent,
    error: query.error,
    fresh: active && visible && !query.error,
  }
}

export function agentNameOptions(agentId: string) {
  return queryOptions({
    queryKey: ["agents", agentId, "name"],
    queryFn: async ({ signal }) => {
      const response = await getAgent(GetAgentRequest.create({ agentId }), {
        signal,
      })
      if (!response.agent)
        throw new ApiError("Missing node", {
          kind: "decode",
          localMessage: { key: "common.errors.emptyResponse" },
        })
      return { agentId: response.agent.agentId, name: response.agent.name }
    },
    staleTime: 5000,
  })
}

export function agentStatusOptions(agentId: string, sessionId: string) {
  return queryOptions({
    queryKey: ["agents", agentId, "status", sessionId],
    queryFn: ({ signal }) =>
      getAgentStatus(GetAgentRequest.create({ agentId }), { signal }),
    refetchInterval: 5000,
    gcTime: 0,
  })
}

export const agentUpgradeMutationKey = ["agents", "upgrade"] as const

export function agentUpgradeIgnoreMutationOptions(client: QueryClient) {
  return mutationOptions({
    mutationFn: ({ agentId, version }: { agentId: string; version: string }) =>
      setAgentUpgradeIgnore(agentId, version),
    onSuccess: () =>
      client.invalidateQueries({ queryKey: ["agents", "upgradeStatus"] }),
  })
}

export function agentUpgradeStatusOptions(
  agentIds: string[],
  enabled: boolean,
  fastPoll = false
) {
  const sorted = [...new Set(agentIds.filter(Boolean))].sort()
  return queryOptions({
    queryKey: ["agents", "upgradeStatus", sorted],
    queryFn: ({ signal }) => getAgentUpgradeStatus(sorted, { signal }),
    enabled: enabled && sorted.length > 0,
    refetchInterval:
      enabled && sorted.length > 0
        ? (query) => {
            if (fastPoll) return 1000
            const hasActiveUpgrade = Object.values(
              query.state.data?.items ?? {}
            ).some(
              (item) => item.phase !== "succeeded" && item.phase !== "failed"
            )
            if (hasActiveUpgrade) return 2000
            const hasActiveInstall = Object.values(
              query.state.data?.installs ?? {}
            ).some((byComp) =>
              Object.values(byComp).some(
                (item) =>
                  item && item.phase !== "succeeded" && item.phase !== "failed"
              )
            )
            return hasActiveInstall ? 1000 : 5000
          }
        : false,
    staleTime: 1000,
  })
}

export function agentReleasesOptions(enabled = true) {
  return queryOptions({
    queryKey: ["agents", "releases"],
    queryFn: ({ signal }) => getAgentReleases(false, { signal }),
    enabled,
    staleTime: 5 * 60_000,
    retry: false,
  })
}

export const agentCreateKey = ["agents", "create"] as const
export const agentMutationKey = (agentId: string) =>
  ["agents", agentId, "mutate"] as const

export function agentCreateOptions(client: QueryClient) {
  return mutationOptions({
    mutationKey: agentCreateKey,
    mutationFn: async (name: string) => {
      const response = await createAgent(
        CreateAgentRequest.create({ name, ephemeral: false })
      )
      if (!response.agent?.agentId)
        throw new ApiError("Missing node", {
          kind: "decode",
          localMessage: { key: "common.errors.emptyResponse" },
        })
      return response
    },
    onSettled: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: ["agents", "list"] }),
        client.invalidateQueries({ queryKey: ["frpServers"] }),
        client.invalidateQueries({ queryKey: ["platform"] }),
      ]).then(() => undefined),
  })
}

export function agentMutationOptions(client: QueryClient, agentId: string) {
  return mutationOptions({
    mutationKey: agentMutationKey(agentId),
    onMutate: () =>
      Promise.all([
        client.cancelQueries({ queryKey: ["agents", agentId] }),
        client.cancelQueries({ queryKey: ["frp", agentId] }),
        client.cancelQueries({ queryKey: ["frpServers"] }),
      ]).then(() => undefined),
    mutationFn: (
      params:
        | { action: "start" | "stop" | "delete"; expectedVersion: bigint }
        | { action: "rename"; name: string; expectedVersion: bigint }
    ) => {
      if (params.action === "rename")
        return updateAgent(
          AgentInfo.create({
            agentId,
            name: params.name,
            version: params.expectedVersion,
          })
        )
      const request = { agentId, expectedVersion: params.expectedVersion }
      if (params.action === "delete")
        return deleteAgent(DeleteAgentRequest.create(request))
      if (params.action === "start")
        return startAgent(StartAgentRequest.create(request))
      return stopAgent(StopAgentRequest.create(request))
    },
    // 响应丢失或版本冲突也重读；不把写入成功当成运行已完成。
    onSettled: () =>
      Promise.all([
        client.invalidateQueries({
          queryKey: ["agents", agentId],
          refetchType: "none",
        }),
        client.invalidateQueries({ queryKey: ["agents", agentId, "name"] }),
        client.invalidateQueries({ queryKey: ["agents", "list"] }),
        client.invalidateQueries({
          queryKey: ["frp", agentId],
          refetchType: "none",
        }),
        client.invalidateQueries({ queryKey: ["frpServers"] }),
        client.invalidateQueries({ queryKey: ["platform"] }),
      ]).then(() => undefined),
  })
}
