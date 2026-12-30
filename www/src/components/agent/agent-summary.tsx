import { useTranslation } from "react-i18next"
import { ResourceStatusBadge } from "@/components/base/status-badge"
import { CopyButton } from "@/components/base/copy-button"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  OverviewLayout,
  OverviewSection,
  ResourceDetails,
} from "@/components/base/detail-overview"
import {
  InformationFields,
  InformationField,
} from "@/components/base/basic-information"
import { AgentDesiredState } from "@/lib/pb/types_agent"
import {
  formatAgentLastSeen,
  getAgentConnectionStatus,
} from "@/lib/agent-connection"
import { desiredStateKey } from "@/lib/resource-status"
import type { AgentInfo } from "@/lib/pb/types_agent"
import type { GetAgentStatusResponse } from "@/lib/pb/api_agent"
import { formatTimestamp, formatNumber } from "@/i18n"
import type { Locale } from "@/i18n"
import type { AgentRuntimeEnv } from "@/lib/api/agent"
import { getOSPlatformDetail, getRuntimeSummary } from "@/lib/agent-runtime"

export function AgentSummary({
  agent,
  probe,
  runtimeEnv,
  onInstallWorkerd,
  onInstallWireGuard,
}: {
  agent: AgentInfo
  probe?: GetAgentStatusResponse
  runtimeEnv?: AgentRuntimeEnv
  onInstallWorkerd?: () => void
  onInstallWireGuard?: () => void
}) {
  const { t, i18n } = useTranslation()
  const language = i18n.resolvedLanguage as Locale
  const online = agent.connection?.online
  const validProbe =
    online && probe?.connection?.sessionId === agent.connection?.sessionId
      ? probe
      : undefined
  return (
    <>
      <OverviewLayout
        balanced
        aside={
          <OverviewSection title={t("agent.detail.environment")}>
            <InformationFields>
              <InformationField label={t("agent.detail.platform")}>
                {getOSPlatformDetail(
                  runtimeEnv,
                  validProbe?.version?.platform
                ) || t("common.notReported")}
              </InformationField>
              {runtimeEnv && (
                <InformationField label={t("agent.runtime.label")}>
                  {getRuntimeSummary(runtimeEnv, t)}
                </InformationField>
              )}
              {(runtimeEnv?.binary_type === "agent" ||
                runtimeEnv?.binary_type === "agent-lite" ||
                runtimeEnv?.binary_type === "full") && (
                <InformationField label={t("agent.runtime.binaryType")}>
                  <Badge variant="secondary" className="text-ui">
                    {t(
                      runtimeEnv.binary_type === "agent-lite"
                        ? "agent.runtime.binaryAgentLite"
                        : runtimeEnv.binary_type === "agent"
                          ? "agent.runtime.binaryAgent"
                          : "agent.runtime.binaryFull"
                    )}
                  </Badge>
                </InformationField>
              )}
              {runtimeEnv?.has_workerd !== undefined && (
                <InformationField label="workerd">
                  {runtimeEnv.has_workerd ? (
                    <div className="flex min-w-0 flex-wrap items-center gap-2">
                      <Badge
                        variant="outline"
                        className="border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
                      >
                        {t("agent.runtime.installed")}
                      </Badge>
                      {runtimeEnv.workerd_path && (
                        <span
                          className="max-w-full truncate font-mono text-xs text-muted-foreground"
                          title={runtimeEnv.workerd_path}
                        >
                          {runtimeEnv.workerd_path}
                        </span>
                      )}
                    </div>
                  ) : (
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge
                        variant="outline"
                        className="border-amber-500/40 bg-amber-500/10 text-amber-800 dark:text-amber-200"
                      >
                        {t("agent.runtime.notInstalled")}
                      </Badge>
                      {online && onInstallWorkerd && (
                        <Button
                          type="button"
                          size="sm"
                          variant="outline"
                          className="h-6 px-2 text-xs"
                          onClick={onInstallWorkerd}
                        >
                          {t("worker.install")}
                        </Button>
                      )}
                    </div>
                  )}
                </InformationField>
              )}
              {runtimeEnv?.has_wireguard !== undefined && (
                <InformationField label="WireGuard">
                  {runtimeEnv.has_wireguard ? (
                    <div className="flex min-w-0 flex-wrap items-center gap-2">
                      <Badge
                        variant="outline"
                        className="border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
                      >
                        {t("agent.runtime.installed")}
                      </Badge>
                      {runtimeEnv.wireguard_path && (
                        <span
                          className="max-w-full truncate font-mono text-xs text-muted-foreground"
                          title={runtimeEnv.wireguard_path}
                        >
                          {runtimeEnv.wireguard_path}
                        </span>
                      )}
                    </div>
                  ) : (
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge
                        variant="outline"
                        className="border-amber-500/40 bg-amber-500/10 text-amber-800 dark:text-amber-200"
                      >
                        {t("agent.runtime.notInstalled")}
                      </Badge>
                      {runtimeEnv.os.toLowerCase() === "windows" &&
                        online &&
                        onInstallWireGuard && (
                          <Button
                            type="button"
                            size="sm"
                            variant="outline"
                            className="h-6 px-2 text-xs"
                            onClick={onInstallWireGuard}
                          >
                            {t("wg.installWireGuard")}
                          </Button>
                        )}
                    </div>
                  )}
                </InformationField>
              )}
              <InformationField label={t("agent.columns.desiredState")}>
                {t(desiredStateKey(agent.desiredState))}
              </InformationField>
            </InformationFields>
            {agent.desiredState === AgentDesiredState.STOPPED && (
              <p className="text-ui color-muted">
                {t("agent.detail.stoppedHint")}
              </p>
            )}
          </OverviewSection>
        }
      >
        <OverviewSection title={t("agent.detail.controlConnection")}>
          <InformationFields>
            <InformationField label={t("agent.columns.connection")}>
              <ResourceStatusBadge status={getAgentConnectionStatus(agent)} />
            </InformationField>
            <InformationField label={t("agent.detail.latency")}>
              {validProbe
                ? `${formatNumber(validProbe.latencyMs, language)} ms`
                : t("common.notReported")}
            </InformationField>
            <InformationField label={t("agent.detail.address")}>
              {validProbe?.remoteAddress || t("common.notReported")}
            </InformationField>
            <InformationField label={t("agent.detail.connectedAt")}>
              {formatTimestamp(validProbe?.connectedAtMs ?? 0n, language) ??
                t("common.notReported")}
            </InformationField>
            <InformationField label={t("agent.columns.lastSeen")}>
              {formatAgentLastSeen(agent, language, t)}
            </InformationField>
          </InformationFields>
        </OverviewSection>
      </OverviewLayout>
    </>
  )
}

export function AgentResourceDetails({ agent }: { agent: AgentInfo }) {
  const { t, i18n } = useTranslation()
  const language = i18n.resolvedLanguage as Locale
  return (
    <ResourceDetails>
      <InformationFields>
        <InformationField label={t("agent.detail.id")}>
          <div className="flex min-w-0 items-center gap-2">
            <span className="min-w-0 wrap-anywhere">{agent.agentId}</span>
            <CopyButton
              value={agent.agentId}
              label={t("common.actions.copyLabel", {
                label: t("agent.detail.id"),
              })}
            />
          </div>
        </InformationField>
        <InformationField label={t("common.targetConfigVersion")}>
          {formatNumber(agent.version, language)}
        </InformationField>
      </InformationFields>
    </ResourceDetails>
  )
}
