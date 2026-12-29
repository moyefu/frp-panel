import { useState } from "react"
import { useInfiniteQuery, useQueries } from "@tanstack/react-query"
import { Link, useLocation } from "react-router"
import { useTranslation } from "react-i18next"
import { EntityCombobox } from "@/components/base/entity-combobox"
import type { EntitySelection } from "@/components/base/entity-combobox"
import { StatusBadge } from "@/components/base/status-badge"
import { listAgents } from "@/lib/api/agent"
import { ListAgentsRequest } from "@/lib/pb/api_agent"
import { agentNameOptions } from "@/lib/query/agent"
import {
  getAgentConnectionStatus,
  sortAgentsOnlineFirst,
} from "@/lib/agent-connection"

export function AgentCombobox({
  agentIds,
  onlineOnly = false,
  label,
  placeholder,
  ...props
}: EntitySelection & {
  disabled?: boolean
  onlineOnly?: boolean
  label?: string
  placeholder?: string
  allowEmpty?: boolean
  fieldError?: string
  agentIds?: string[]
}) {
  const { t } = useTranslation()
  const location = useLocation()
  const [keyword, setKeyword] = useState("")
  const [open, setOpen] = useState(false)
  const selected = props.multiple
    ? props.value
    : props.value
      ? [props.value]
      : []
  const search = useInfiniteQuery({
    queryKey: ["agents", "combobox", keyword],
    initialPageParam: 1,
    queryFn: ({ pageParam, signal }) =>
      listAgents(
        ListAgentsRequest.create({
          keyword,
          page: pageParam,
          pageSize: 50,
          includeHidden: false,
        }),
        { signal }
      ),
    getNextPageParam: (last, _pages, page) =>
      BigInt(page * 50) < last.total ? page + 1 : undefined,
    enabled: open && !props.disabled && !agentIds,
    gcTime: 0,
  })
  const options = sortAgentsOnlineFirst(
    search.data?.pages.flatMap((page) => page.agents) ?? []
  ).map((agent) => {
    const status = getAgentConnectionStatus(agent)
    return {
      id: agent.agentId,
      disabled:
        onlineOnly &&
        (!agent.connection?.online || !agent.connection.sessionId),
      leading: (
        <StatusBadge
          tone={status.tone}
          confirmed={status.confirmed}
          className="shrink-0 text-(--status-color)!"
        >
          {t(status.labelKey)}
        </StatusBadge>
      ),
      label: agent.name,
      description:
        agent.connection?.online && agent.connection.programVersion
          ? agent.connection.programVersion
          : undefined,
    }
  })
  const records = useQueries({
    queries: (agentIds ?? selected).map((id) => ({
      ...agentNameOptions(id),
      refetchInterval: false,
      enabled: !!agentIds || !options.some((option) => option.id === id),
    })),
  })
  const selectedOptions = records.flatMap((record) =>
    record.data ? [{ id: record.data.agentId, label: record.data.name }] : []
  )
  return (
    <EntityCombobox
      {...props}
      label={label ?? t("ingress.node")}
      placeholder={
        placeholder ??
        t(
          props.multiple || props.allowEmpty
            ? "service.allNodes"
            : "ingress.selectNode"
        )
      }
      options={
        agentIds
          ? selectedOptions.filter((option) =>
              option.label.toLowerCase().includes(keyword.toLowerCase())
            )
          : options
      }
      selectedOptions={selectedOptions}
      emptyText={agentIds ? undefined : t("agent.empty.title")}
      emptyAction={
        agentIds ? undefined : (
          <Link
            className="text-link"
            to={`/agents?dialog=create&returnTo=${encodeURIComponent(location.pathname + location.search)}`}
          >
            {t("agent.create.action")}
          </Link>
        )
      }
      loading={search.isFetching || records.some((record) => record.isFetching)}
      error={search.error || records.find((record) => record.error)?.error}
      hasMore={!agentIds && !!search.hasNextPage}
      onMore={() => {
        void search.fetchNextPage()
      }}
      onRetry={() => {
        void search.refetch()
        for (const record of records) if (record.error) void record.refetch()
      }}
      onSearch={setKeyword}
      onOpenChange={setOpen}
    />
  )
}
