import { DataTableActions } from "@/components/base/data-table-actions"
import { Link } from "react-router"
import { useTranslation } from "react-i18next"
import { AlertTriangleIcon } from "lucide-react"
import { DataTable } from "@/components/base/data-table"
import { ResourceStatusBadge } from "@/components/base/status-badge"
import { Button } from "@/components/ui/button"
import { getAgentConnectionStatus } from "@/lib/agent-connection"
import type { AgentRuntimeEnv } from "@/lib/api/agent"
import {
  DropdownMenuGroup,
  DropdownMenuItem,
} from "@/components/ui/dropdown-menu"
import type { useWorkerDeployments } from "./worker-data"
export function WorkerDeployments({
  deployments,
  runtimeEnvs,
  returnTo,
  pending,
  onRedeploy,
  onInstall,
}: {
  deployments: ReturnType<typeof useWorkerDeployments>
  runtimeEnvs?: Record<string, AgentRuntimeEnv>
  returnTo: string
  pending: boolean
  onRedeploy: (id: string) => void
  onInstall: (id: string) => void
}) {
  const { t } = useTranslation()
  return (
    <DataTable
      caption={t("worker.deployments")}
      getRowId={(node) => node.id}
      result={{ state: "ready", rows: deployments }}
      empty={t("worker.noNodes")}
      columns={[
        {
          id: "node",
          header: t("service.node"),
          className: "w-px",
          cell: (node) => (
            <Link
              className="block max-w-56 truncate text-link"
              to={`/agents/detail?id=${encodeURIComponent(node.id)}&returnTo=${encodeURIComponent(returnTo)}`}
            >
              {node.agent?.name ?? node.id}
            </Link>
          ),
        },
        {
          id: "connection",
          header: t("worker.connectionColumn"),
          cell: (node) =>
            node.agentPending && !node.agent ? (
              <span className="text-ui color-muted">{t("common.loading")}</span>
            ) : (
              <ResourceStatusBadge
                status={getAgentConnectionStatus(
                  node.agentError ? undefined : node.agent
                )}
              />
            ),
        },
        {
          id: "status",
          header: t("worker.statusColumn"),
          cell: (node) => {
            const isOnline = !!node.agent?.connection?.online && !node.agentError
            const missingWorkerd =
              isOnline && runtimeEnvs?.[node.id]?.has_workerd === false
            return (
              <div className="flex flex-wrap items-center gap-1.5">
                <ResourceStatusBadge status={node.status} />
                {missingWorkerd && (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={pending}
                    className="h-6 gap-1 border-amber-500/40 bg-amber-500/10 px-2 text-xs text-amber-800 hover:bg-amber-500/20 dark:text-amber-200"
                    onClick={() => onInstall(node.id)}
                  >
                    <AlertTriangleIcon className="size-3.5 shrink-0" />
                    {t("worker.workerdMissing")} · {t("worker.install")}
                  </Button>
                )}
              </div>
            )
          },
        },
        {
          id: "applied",
          header: t("common.appliedConfigVersion"),
          cell: (node) => String(node.report?.runtime?.appliedVersion ?? "—"),
        },
        {
          id: "actions",
          header: t("worker.actionsColumn"),
          className: "w-px",
          cell: (node) => (
            <DataTableActions
              label={t("worker.actions", { name: node.agent?.name ?? node.id })}
            >
              <DropdownMenuGroup>
                {(["terminal", "logs"] as const).map((kind) => (
                  <DropdownMenuItem
                    key={kind}
                    disabled={
                      !!node.agentError || !node.agent?.connection?.online
                    }
                    title={
                      node.agent?.connection?.online
                        ? undefined
                        : t("worker.offlineAction")
                    }
                    render={
                      <Link
                        to={`/debug?agentId=${encodeURIComponent(node.id)}&type=${kind}`}
                      />
                    }
                  >
                    {t(
                      kind === "terminal"
                        ? "debug.terminal.title"
                        : "debug.logs.title"
                    )}
                  </DropdownMenuItem>
                ))}
                <DropdownMenuItem
                  disabled={
                    pending ||
                    !!node.agentError ||
                    !node.agent?.connection?.online
                  }
                  title={
                    !node.agent?.connection?.online
                      ? t("worker.offlineAction")
                      : undefined
                  }
                  onClick={() => onRedeploy(node.id)}
                >
                  {t("worker.redeploy")}
                </DropdownMenuItem>
                <DropdownMenuItem
                  disabled={
                    pending ||
                    !!node.agentError ||
                    !node.agent?.connection?.online
                  }
                  title={
                    !node.agent?.connection?.online
                      ? t("worker.offlineAction")
                      : undefined
                  }
                  onClick={() => onInstall(node.id)}
                >
                  {t("worker.install")}
                </DropdownMenuItem>
              </DropdownMenuGroup>
            </DataTableActions>
          ),
        },
      ]}
    />
  )
}
