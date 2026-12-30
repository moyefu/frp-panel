import { useEffect, useState } from "react"
import { useStore } from "@nanostores/react"
import { Link, useSearchParams, useNavigate } from "react-router"
import { useTranslation } from "react-i18next"
import { BellOffIcon, RefreshCwIcon, UploadIcon } from "lucide-react"
import {
  useQuery,
  useMutation,
  useQueryClient,
  useIsMutating,
} from "@tanstack/react-query"
import type { UseQueryResult } from "@tanstack/react-query"
import {
  agentDetailOptions,
  agentReleasesOptions,
  agentStatusOptions,
  agentMutationOptions,
  agentMutationKey,
  agentUpgradeIgnoreMutationOptions,
  agentUpgradeMutationKey,
  agentUpgradeStatusOptions,
} from "@/lib/query/agent"
import { getAgentConnectionStatus } from "@/lib/agent-connection"
import { getContainerLabel, getOSLabel } from "@/lib/agent-runtime"
import { isAgentUpgradeAvailable, isAgentUpgradeIgnored } from "@/lib/version"
import { Badge } from "@/components/ui/badge"
import { $session, isSessionCurrent } from "@/lib/api/session"
import { installAgentWorkerd } from "@/lib/api/agent"
import {
  InstallAgentWorkerdRequest,
  type GetAgentResponse,
} from "@/lib/pb/api_agent"
import { getReturnTarget } from "@/lib/return-path"
import type { ReturnTarget } from "@/lib/return-path"
import { notifyFailure, notifySuccess } from "@/lib/notify"
import { usePageVisible } from "@/lib/query/visibility"
import { refreshResourceQueries } from "@/lib/query/resource-refresh"
import { DetailPageState } from "@/components/base/detail-page-state"
import { getBlockedReason } from "@/lib/blocked-reason"
import { PageLayout } from "@/components/base/page-layout"
import { entityIcons } from "@/lib/entity-icons"
import { OverviewSection } from "@/components/base/detail-overview"
import { RequestError } from "@/components/base/request-error"
import { Button } from "@/components/ui/button"
import { ResourceStatusBadge } from "@/components/base/status-badge"
import { Tabs, TabsTrigger, TabsContent } from "@/components/ui/tabs"
import { ScrollableTabsList } from "@/components/base/scrollable-tabs-list"
import { AgentSummary, AgentResourceDetails } from "./agent-summary"
import { AgentHostMetrics } from "./agent-host-metrics"
import { AgentRuntimeGraph } from "./agent-runtime-graph"
import { AgentConnection } from "./agent-connection"
import { AgentSettings } from "./agent-settings"
import { AgentInstances } from "./agent-instances"
import { AgentUpgradeDialog } from "./agent-upgrade-dialog"
import { WireGuardInstallDialog } from "@/components/wireguard/wireguard-install-dialog"
import { WorkerdInstallDialog } from "@/components/worker/workerd-install-dialog"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"

export function AgentDetail() {
  const { user } = useStore($session)
  const [params] = useSearchParams()
  const { t } = useTranslation()
  const client = useQueryClient()
  const visible = usePageVisible()
  const id = params.get("id") ?? ""
  const back = getReturnTarget(params.get("returnTo"), "/agents")
  const upgrading = useIsMutating({ mutationKey: agentUpgradeMutationKey }) > 0
  const mutating = useIsMutating({ mutationKey: agentMutationKey(id) }) > 0
  const pending = mutating || upgrading
  const node = useQuery({
    ...agentDetailOptions(id),
    enabled: !!id && visible && !pending,
  })
  useEffect(() => {
    if (!visible) void client.cancelQueries({ queryKey: ["agents", id] })
  }, [client, id, visible])
  return (
    <DetailPageState
      icon={entityIcons.node}
      id={id}
      title={t("agent.detail.title")}
      entity={t("entities.node.name")}
      back={back}
      missingIdText={t("agent.detail.missingId")}
      query={node}
    >
      {(response) => (
        <AgentDetailEditor
          key={`${user?.tenantID}:${user?.userID}:${id}`}
          agentId={id}
          response={response}
          node={node}
          back={back}
          pending={pending}
        />
      )}
    </DetailPageState>
  )
}

function AgentDetailEditor({
  agentId,
  response,
  node,
  back,
  pending,
}: {
  agentId: string
  response: GetAgentResponse
  node: UseQueryResult<GetAgentResponse>
  back: ReturnTarget
  pending: boolean
}) {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const navigate = useNavigate()
  const tab = ["connection", "settings"].includes(params.get("tab") ?? "")
    ? params.get("tab")!
    : "overview"
  const client = useQueryClient()
  const visible = usePageVisible()
  const mutation = useMutation(agentMutationOptions(client, agentId))
  const [upgradeOpen, setUpgradeOpen] = useState(false)
  const [upgradeInitialVersion, setUpgradeInitialVersion] = useState<string>()
  const [wgInstallOpen, setWgInstallOpen] = useState(false)
  const [workerdInstallOpen, setWorkerdInstallOpen] = useState(false)
  const workerdInstall = useMutation({
    retry: false,
    mutationFn: (downloadUrl: string) =>
      installAgentWorkerd(
        InstallAgentWorkerdRequest.create({
          agentId,
          downloadUrl,
        })
      ),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["agents"] })
      void client.invalidateQueries({ queryKey: ["workers"] })
    },
  })
  const agent = response.agent!
  const status = useQuery({
    ...agentStatusOptions(agentId, agent.connection?.sessionId ?? ""),
    enabled:
      visible && !pending && node.isSuccess && !!agent.connection?.online,
  })
  const upgradeStatus = useQuery(
    agentUpgradeStatusOptions([agentId], visible && !!agentId)
  )
  const ignoreUpgrade = useMutation(agentUpgradeIgnoreMutationOptions(client))
  const releases = useQuery(agentReleasesOptions(visible))
  const runtimeEnv = upgradeStatus.data?.runtimeEnvs?.[agentId]
  const ignoredVersion = upgradeStatus.data?.ignoredVersions?.[agentId]
  const osLabel = getOSLabel(runtimeEnv)
  const containerLabel = getContainerLabel(runtimeEnv, t)
  const latestVersion = releases.data?.latest_version
  const isContainerPID1 =
    !!runtimeEnv?.is_container && runtimeEnv.launch_mode !== "direct"
  const upgradeIgnored = isAgentUpgradeIgnored(ignoredVersion, latestVersion)
  const canUpgradeNow =
    !!agent.connection?.online &&
    !!agent.connection.sessionId &&
    isAgentUpgradeAvailable(agent.connection.programVersion, latestVersion)
  async function toggleIgnoreUpgrade(version: string) {
    try {
      await ignoreUpgrade.mutateAsync({ agentId, version })
      notifySuccess(
        t(
          version ? "agentUpgrade.ignoredToast" : "agentUpgrade.restoredToast",
          {
            name: agent.name,
            version: version || latestVersion || "",
          }
        )
      )
    } catch (failure) {
      notifyFailure(failure, t)
    }
  }
  const probe = node.isError || status.isError ? undefined : status.data
  const refresh = () => {
    void refreshResourceQueries(client)
  }
  async function performAgentMutation(action: "start" | "stop" | "delete") {
    if (
      client.isMutating({ mutationKey: agentUpgradeMutationKey }) ||
      client.isMutating({ mutationKey: agentMutationKey(agentId) }) ||
      !node.isSuccess ||
      node.isFetching ||
      node.isStale
    )
      throw Error("Node record is being refreshed")
    await mutation.mutateAsync(
      { action, expectedVersion: agent.version },
      {
        onSuccess: () => {
          if (action === "delete") {
            client.removeQueries({ queryKey: ["agents", agentId] })
            notifySuccess(t("edit.deleted", { name: agent.name }))
            void navigate(back.to)
          }
        },
      }
    )
  }

  async function performAgentRename(name: string) {
    if (
      client.isMutating({ mutationKey: agentUpgradeMutationKey }) ||
      client.isMutating({ mutationKey: agentMutationKey(agentId) }) ||
      !node.isSuccess ||
      node.isFetching ||
      node.isStale
    )
      throw Error("Node record is being refreshed")
    await mutation.mutateAsync({
      action: "rename",
      name,
      expectedVersion: agent.version,
    })
  }

  return (
    <PageLayout
      icon={entityIcons.node}
      title={agent.name}
      titleExtra={
        <div className="flex flex-wrap items-center gap-2">
          <ResourceStatusBadge status={getAgentConnectionStatus(agent)} />
          {osLabel && (
            <Badge variant="secondary" className="text-ui">
              {osLabel}
            </Badge>
          )}
          {containerLabel && (
            <Badge variant="outline" className="text-ui">
              {containerLabel}
            </Badge>
          )}
          {canUpgradeNow && latestVersion && !upgradeIgnored && (
            <>
              <button
                type="button"
                className="cursor-pointer"
                title={t(
                  isContainerPID1
                    ? "agentUpgrade.imageUpdateTooltip"
                    : "agentUpgrade.updateTooltip",
                  { version: latestVersion }
                )}
                onClick={() => {
                  setUpgradeInitialVersion(latestVersion)
                  setUpgradeOpen(true)
                }}
              >
                <Badge
                  variant="outline"
                  className={
                    isContainerPID1
                      ? "border-warning/40 bg-warning/10 text-warning text-ui"
                      : "border-primary/40 bg-primary/10 text-primary text-ui"
                  }
                >
                  {t(
                    isContainerPID1
                      ? "agentUpgrade.imageUpdateAvailable"
                      : "agentUpgrade.updateAvailable",
                    { version: latestVersion }
                  )}
                </Badge>
              </button>
              <button
                type="button"
                disabled={ignoreUpgrade.isPending}
                className="cursor-pointer disabled:opacity-50"
                title={t("agentUpgrade.ignoreVersionAction", {
                  version: latestVersion,
                })}
                onClick={() => void toggleIgnoreUpgrade(latestVersion)}
              >
                <Badge
                  variant="outline"
                  className="text-muted-foreground hover:text-foreground text-ui"
                >
                  <BellOffIcon data-icon="inline-start" />
                  {t("agentUpgrade.ignoreShort")}
                </Badge>
              </button>
            </>
          )}
          {canUpgradeNow && latestVersion && upgradeIgnored && (
            <button
              type="button"
              disabled={ignoreUpgrade.isPending}
              className="cursor-pointer disabled:opacity-50"
              title={t("agentUpgrade.ignoredTooltip", {
                version: latestVersion,
              })}
              onClick={() => void toggleIgnoreUpgrade("")}
            >
              <Badge
                variant="outline"
                className="text-muted-foreground hover:text-foreground text-ui"
              >
                {t("agentUpgrade.ignoredBadge", { version: latestVersion })}
              </Badge>
            </button>
          )}
        </div>
      }
      back={back}
      actions={
        <>
          <Button
            variant="outline"
            disabled={
              pending ||
              !node.isSuccess ||
              node.isFetching ||
              !agent.connection?.online ||
              !agent.connection.sessionId
            }
            onClick={() => {
              setUpgradeInitialVersion(undefined)
              setUpgradeOpen(true)
            }}
          >
            <UploadIcon data-icon="inline-start" />
            {t("agentUpgrade.action")}
          </Button>
          <Button
            variant="outline"
            onClick={refresh}
            disabled={pending || node.isFetching || status.isFetching}
            focusableWhenDisabled
          >
            <RefreshCwIcon data-icon="inline-start" />
            {t("common.actions.refresh")}
          </Button>
          {(["terminal", "logs"] as const).map((kind) => (
            <Button
              key={kind}
              variant="outline"
              nativeButton={false}
              render={
                <Link
                  to={`/debug?agentId=${encodeURIComponent(agentId)}&type=${kind}`}
                />
              }
            >
              {kind === "terminal" ? (
                <entityIcons.terminal data-icon="inline-start" />
              ) : (
                <entityIcons.logs data-icon="inline-start" />
              )}
              {t(
                kind === "terminal"
                  ? "debug.terminal.title"
                  : "debug.logs.title"
              )}
            </Button>
          ))}
        </>
      }
    >
      <AgentUpgradeDialog
        agents={[agent]}
        open={upgradeOpen}
        initialVersion={upgradeInitialVersion}
        onOpenChange={setUpgradeOpen}
      />
      <WireGuardInstallDialog
        open={wgInstallOpen}
        agentId={agentId}
        agentName={agent.name}
        arch={runtimeEnv?.arch}
        onOpenChange={setWgInstallOpen}
      />
      <WorkerdInstallDialog
        open={workerdInstallOpen}
        agentId={agentId}
        agentName={agent.name}
        agentOnline={agent.connection?.online}
        agentSessionId={agent.connection?.sessionId}
        pending={workerdInstall.isPending}
        error={workerdInstall.error}
        onOpenChange={(open) => {
          if (!open && !workerdInstall.isPending) setWorkerdInstallOpen(false)
        }}
        onSubmit={(resolvedUrl) => {
          const origin = $session.get()
          void workerdInstall
            .mutateAsync(resolvedUrl)
            .then(() => {
              if (isSessionCurrent(origin)) {
                setWorkerdInstallOpen(false)
                notifySuccess(
                  t("worker.installSuccess", { node: agent.name || agentId })
                )
              }
            })
            .catch(() => {})
        }}
      />
      {runtimeEnv?.os?.toLowerCase() === "windows" &&
        runtimeEnv.has_wireguard === false &&
        !!agent.connection?.online && (
          <Alert variant="warning">
            <AlertTitle>{t("wg.windowsMissingTitle")}</AlertTitle>
            <AlertDescription className="flex flex-wrap items-center justify-between gap-2">
              <span>{t("wg.windowsMissingDescription")}</span>
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => setWgInstallOpen(true)}
              >
                {t("wg.installWireGuard")}
              </Button>
            </AlertDescription>
          </Alert>
        )}
      {!!node.error && <RequestError error={node.error} onRetry={refresh} />}
      {!!status.error && (
        <RequestError error={status.error} onRetry={refresh} />
      )}
      <Tabs
        value={tab}
        onValueChange={(value) => {
          if (typeof value === "string")
            setParams((previous) => {
              const next = new URLSearchParams(previous)
              next.set("tab", value)
              return next
            })
        }}
        className="gap-4"
      >
        <ScrollableTabsList aria-label={t("agent.detail.title")}>
          {(["overview", "connection", "settings"] as const).map((value) => (
            <TabsTrigger key={value} value={value}>
              {t(
                value === "overview"
                  ? "navigation.overview"
                  : `agent.tabs.${value}`
              )}
            </TabsTrigger>
          ))}
        </ScrollableTabsList>
        <TabsContent value="overview" keepMounted>
          <div className="flex min-w-0 flex-col gap-4">
            <AgentRuntimeGraph
              agent={agent}
              active={tab === "overview" && !pending && !node.isError}
            />
            <AgentSummary
              agent={agent}
              probe={probe}
              runtimeEnv={runtimeEnv}
              onInstallWorkerd={() => {
                workerdInstall.reset()
                setWorkerdInstallOpen(true)
              }}
              onInstallWireGuard={() => setWgInstallOpen(true)}
            />
            <AgentHostMetrics
              agent={agent}
              active={visible && tab === "overview"}
            />
            <OverviewSection title={t("agent.tabs.resources")}>
              <AgentInstances
                agent={agent}
                active={tab === "overview" && !pending}
              />
            </OverviewSection>
            <AgentResourceDetails agent={agent} />
          </div>
        </TabsContent>
        <TabsContent value="connection" keepMounted>
          <AgentConnection
            agent={agent}
            secret={response.secret}
            active={tab === "connection"}
          />
        </TabsContent>
        <TabsContent value="settings" keepMounted>
          <AgentSettings
            agent={agent}
            pending={pending}
            canMutate={node.isSuccess && !node.isFetching && !node.isStale}
            blockedReason={getBlockedReason(t, {
              error: node.error,
              dirty: false,
            })}
            onMutation={performAgentMutation}
            onRename={performAgentRename}
          />
        </TabsContent>
      </Tabs>
    </PageLayout>
  )
}
