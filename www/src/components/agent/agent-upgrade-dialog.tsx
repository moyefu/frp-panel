import { useEffect, useId, useMemo, useRef, useState } from "react"
import type { FormEvent } from "react"
import { useStore } from "@nanostores/react"
import { useTranslation } from "react-i18next"
import {
  useIsMutating,
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"
import { InfoIcon, RefreshCwIcon, UploadIcon } from "lucide-react"
import { getAgent, getAgentReleases, upgradeAgent } from "@/lib/api/agent"
import type { AgentUpgradePhase, AgentUpgradeProgress } from "@/lib/api/agent"
import { $session, isSessionCurrent } from "@/lib/api/session"
import { GetAgentRequest, UpgradeAgentRequest } from "@/lib/pb/api_agent"
import type { AgentInfo } from "@/lib/pb/types_agent"
import { getAgentConnectionStatus } from "@/lib/agent-connection"
import { getContainerLabel } from "@/lib/agent-runtime"
import {
  agentDetailOptions,
  agentMutationKey,
  agentReleasesOptions,
  agentUpgradeMutationKey,
  agentUpgradeStatusOptions,
  agentStatusOptions,
} from "@/lib/query/agent"
import { ConfigurationLayout } from "@/components/base/configuration-layout"
import { AgentCombobox } from "./agent-combobox"
import { platformOptions } from "@/lib/query/platform"
import {
  GITHUB_PROXY_CUSTOM,
  GITHUB_PROXY_DIRECT,
  GITHUB_PROXY_PRESETS,
  matchGithubProxyPreset,
} from "@/lib/agent-install"
import {
  $connectionPreferences,
  resolveConnectionPreferences,
} from "@/lib/connection-preferences"
import { RequestError } from "@/components/base/request-error"
import { ResourceStatusBadge } from "@/components/base/status-badge"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Spinner } from "@/components/ui/spinner"

const textFieldLabels = {
  version: "agentUpgrade.version",
  downloadUrl: "agentUpgrade.downloadUrl",
  githubProxy: "agentUpgrade.githubProxy",
  httpProxy: "agentUpgrade.httpProxy",
  serviceName: "agentUpgrade.serviceName",
} as const

const CUSTOM_VERSION_VALUE = "__custom__"

type AgentUpgradeDialogProps = {
  agents: AgentInfo[]
  open: boolean
  onOpenChange: (open: boolean) => void
  defaultGithubProxy?: string
  allowSelection?: boolean
  initialVersion?: string
}

export function AgentUpgradeDialog(props: AgentUpgradeDialogProps) {
  const pending = useIsMutating({ mutationKey: agentUpgradeMutationKey }) > 0
  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!pending) props.onOpenChange(open)
      }}
    >
      {props.open && <AgentUpgradeForm {...props} />}
    </Dialog>
  )
}

function AgentUpgradeForm({
  agents,
  onOpenChange,
  defaultGithubProxy,
  allowSelection = false,
  initialVersion,
}: AgentUpgradeDialogProps) {
  const { t } = useTranslation()
  const id = useId()
  const client = useQueryClient()
  const session = useStore($session)
  const preferences = useStore($connectionPreferences)
  const platform = useQuery(platformOptions)
  const proxyDefault = preferences.useServerGithubProxy
    ? resolveConnectionPreferences(platform.data).githubProxyUrl
    : preferences.githubProxyUrl
  const [sessionOrigin] = useState(session)
  const sessionCurrent =
    session.user === sessionOrigin.user &&
    (!!sessionOrigin.user || session.token === sessionOrigin.token)
  const [targets, setTargets] = useState<string[]>(() =>
    agents.map((agent) => agent.agentId)
  )
  const [source, setSource] = useState("release")
  const [versionDraft, setVersionDraft] = useState<string>()
  const [customVersionSelected, setCustomVersionSelected] = useState(false)
  const [refreshingReleases, setRefreshingReleases] = useState(false)
  const [downloadUrl, setDownloadUrl] = useState("")
  const [useGithubProxy, setUseGithubProxy] = useState(true)
  const [githubProxyDraft, setGithubProxy] = useState<string>()
  const githubProxy = githubProxyDraft ?? defaultGithubProxy ?? proxyDefault
  const [customProxySelected, setCustomProxySelected] = useState(
    () =>
      matchGithubProxyPreset(defaultGithubProxy ?? proxyDefault) ===
      GITHUB_PROXY_CUSTOM
  )
  const [httpProxy, setHttpProxy] = useState("")
  const [serviceName, setServiceName] = useState("frpp-agent-v02")
  const [backup, setBackup] = useState(true)
  const [restartServiceDraft, setRestartServiceDraft] = useState<boolean>()
  const [invalid, setInvalid] = useState<Record<string, string>>({})
  const [outcome, setOutcome] = useState<"accepted" | "uncertain">()
  const mutation = useMutation({
    mutationKey: agentUpgradeMutationKey,
    retry: false,
    mutationFn: async ({
      request,
      targetAgents,
    }: {
      request: UpgradeAgentRequest
      targetAgents: AgentInfo[]
    }) => {
      const records = await Promise.all(
        targetAgents.map((agent) =>
          getAgent(GetAgentRequest.create({ agentId: agent.agentId }))
        )
      )
      if (!isSessionCurrent(sessionOrigin))
        throw Error(t("agentUpgrade.sessionChanged"))
      for (let index = 0; index < targetAgents.length; index++) {
        const before = targetAgents[index]
        const fresh = records[index].agent
        if (
          !fresh?.connection?.online ||
          !fresh.connection.sessionId ||
          fresh.connection.sessionId !== before.connection?.sessionId ||
          client.isMutating({ mutationKey: agentMutationKey(before.agentId) })
        )
          throw Error(
            t("agentUpgrade.connectionChanged", { name: before.name })
          )
      }
      // 下发后失败也可能已有部分节点受理，重试由用户明确触发。
      setOutcome("uncertain")
      return upgradeAgent(request)
    },
    onSuccess: () => {
      if (isSessionCurrent(sessionOrigin)) setOutcome("accepted")
    },
    onSettled: () => {
      if (!isSessionCurrent(sessionOrigin)) return
      return client.invalidateQueries({ queryKey: ["agents"] })
    },
  })
  const busy = useIsMutating({ mutationKey: agentUpgradeMutationKey }) > 0
  const upgradeStatus = useQuery(
    agentUpgradeStatusOptions(targets, sessionCurrent && targets.length > 0, true)
  )
  const releasesQuery = useQuery(agentReleasesOptions(sessionCurrent))
  const progressByAgent = useMemo(
    () => upgradeStatus.data?.items ?? {},
    [upgradeStatus.data?.items]
  )
  const runtimeEnvByAgent = useMemo(
    () => upgradeStatus.data?.runtimeEnvs ?? {},
    [upgradeStatus.data?.runtimeEnvs]
  )
  const latestReleaseTag = releasesQuery.data?.latest_version
  const defaultVersion = initialVersion || latestReleaseTag || "latest"
  const version = versionDraft ?? defaultVersion
  const versionSelectItems = useMemo(() => {
    const items: Array<{ value: string; label: string }> = []
    const seen = new Set<string>()
    for (const rel of releasesQuery.data?.releases ?? []) {
      const tag = rel.tag_name.trim()
      if (!tag || seen.has(tag)) continue
      seen.add(tag)
      let label = tag
      if (latestReleaseTag && tag === latestReleaseTag) {
        label = `${tag} (${t("agentUpgrade.latestBadge")})`
      } else if (rel.prerelease) {
        label = `${tag} (${t("agentUpgrade.prereleaseBadge")})`
      }
      items.push({ value: tag, label })
    }
    if (!seen.has("latest")) {
      seen.add("latest")
      items.push({ value: "latest", label: "latest" })
    }
    if (initialVersion && !seen.has(initialVersion)) {
      seen.add(initialVersion)
      items.unshift({ value: initialVersion, label: initialVersion })
    }
    items.push({
      value: CUSTOM_VERSION_VALUE,
      label: t("agentUpgrade.customVersion"),
    })
    return items
  }, [initialVersion, latestReleaseTag, releasesQuery.data?.releases, t])
  const selectVersionValue =
    customVersionSelected ||
    !versionSelectItems.some(
      (item) => item.value !== CUSTOM_VERSION_VALUE && item.value === version
    )
      ? CUSTOM_VERSION_VALUE
      : version
  const containerTargets = useMemo(
    () => targets.filter((target) => runtimeEnvByAgent[target]?.is_container),
    [runtimeEnvByAgent, targets]
  )
  const allLackServiceManager =
    targets.length > 0 &&
    targets.every(
      (target) =>
        runtimeEnvByAgent[target] &&
        !runtimeEnvByAgent[target].has_service_manager
    )
  const restartService = restartServiceDraft ?? !allLackServiceManager
  async function refreshReleases() {
    if (refreshingReleases || !sessionCurrent) return
    setRefreshingReleases(true)
    try {
      const fresh = await getAgentReleases(true)
      if (isSessionCurrent(sessionOrigin)) {
        client.setQueryData(["agents", "releases"], fresh)
      }
    } catch {
      void releasesQuery.refetch()
    } finally {
      setRefreshingReleases(false)
    }
  }
  const prevSucceededRef = useRef<Set<string>>(new Set())
  useEffect(() => {
    let anyNewSuccess = false
    for (const target of targets) {
      const p = progressByAgent[target]
      if (p?.phase === "succeeded" && !prevSucceededRef.current.has(target)) {
        prevSucceededRef.current.add(target)
        anyNewSuccess = true
      } else if (p && p.phase !== "succeeded") {
        prevSucceededRef.current.delete(target)
      }
    }
    if (anyNewSuccess) {
      void client.invalidateQueries({ queryKey: ["agents"] })
    }
  }, [client, progressByAgent, targets])
  const allTargetsTerminal =
    targets.length > 0 &&
    targets.every((id) => {
      const phase = progressByAgent[id]?.phase
      return phase === "succeeded" || phase === "failed"
    })
  const locked =
    busy || (outcome === "accepted" && !allTargetsTerminal) || !sessionCurrent
  const canSubmitAgain = outcome === "accepted" && allTargetsTerminal
  const records = useQueries({
    queries: targets.map((agentId) => ({
      ...agentDetailOptions(agentId),
      enabled: !busy && sessionCurrent,
    })),
  })
  const probes = useQueries({
    queries: targets.map((agentId, index) => {
      const connection = records[index].data?.agent?.connection
      return {
        ...agentStatusOptions(agentId, connection?.sessionId ?? ""),
        enabled:
          !busy &&
          sessionCurrent &&
          records[index].isSuccess &&
          !!connection?.online,
      }
    }),
  })
  const refreshing =
    records.some((record) => record.isFetching) ||
    probes.some((probe) => probe.isFetching)
  function refresh() {
    for (const record of records) void record.refetch()
    for (const probe of probes) if (probe.isEnabled) void probe.refetch()
  }
  function submit(event: FormEvent) {
    event.preventDefault()
    if (
      locked ||
      client.isMutating({ mutationKey: agentUpgradeMutationKey }) ||
      targets.some((agentId) =>
        client.isMutating({ mutationKey: agentMutationKey(agentId) })
      )
    )
      return
    const issues: Record<string, string> = {}
    const targetAgents = records.flatMap((record) =>
      record.isSuccess && record.data.agent ? [record.data.agent] : []
    )
    if (
      !targets.length ||
      targets.length > 100 ||
      targetAgents.length !== targets.length ||
      targetAgents.some(
        (agent) => !agent.connection?.online || !agent.connection.sessionId
      )
    )
      issues.targets = t("agentUpgrade.selectOnlineNodes")
    for (const [field, value] of [
      ["downloadUrl", source === "url" ? downloadUrl.trim() : ""],
      [
        "githubProxy",
        source === "release" && useGithubProxy ? githubProxy.trim() : "",
      ],
      ["httpProxy", httpProxy.trim()],
    ]) {
      if (!value && field !== "downloadUrl") continue
      if (!value && source !== "url") continue
      try {
        const url = new URL(value)
        if (!["http:", "https:"].includes(url.protocol)) throw Error()
      } catch {
        issues[field] = t("agentUpgrade.invalidUrl")
      }
    }
    setInvalid(issues)
    if (Object.keys(issues).length) return
    mutation.mutate({
      targetAgents,
      request: UpgradeAgentRequest.create({
        agentIds: [...new Set(targets)],
        version: source === "release" ? version.trim() || "latest" : undefined,
        downloadUrl: source === "url" ? downloadUrl.trim() : undefined,
        useGithubProxy: source === "release" && useGithubProxy,
        githubProxy:
          source === "release" && useGithubProxy
            ? githubProxy.trim() || undefined
            : undefined,
        httpProxy: httpProxy.trim() || undefined,
        serviceName: serviceName.trim(),
        backup,
        restartService,
      }),
    })
  }
  function textField(
    field: keyof typeof textFieldLabels,
    value: string,
    change: (value: string) => void,
    placeholder?: string
  ) {
    return (
      <Field data-invalid={!!invalid[field]} data-disabled={locked}>
        <FieldLabel className="text-ui" htmlFor={`${id}-${field}`}>
          {t(textFieldLabels[field])}
        </FieldLabel>
        <Input
          id={`${id}-${field}`}
          value={value}
          onChange={(event) => change(event.target.value)}
          disabled={locked}
          aria-invalid={!!invalid[field]}
          placeholder={placeholder}
        />
        {invalid[field] && (
          <FieldError className="text-ui">{invalid[field]}</FieldError>
        )}
      </Field>
    )
  }
  return (
    <DialogContent
      className="flex max-h-[calc(100dvh-2rem)] flex-col overflow-hidden text-body sm:max-w-2xl"
      showCloseButton={!busy}
    >
      <DialogHeader>
        <DialogTitle className="text-section">
          {t("agentUpgrade.title")}
        </DialogTitle>
        <DialogDescription className="text-ui">
          {t("agentUpgrade.warning")}
        </DialogDescription>
      </DialogHeader>
      <form
        id={id}
        onSubmit={submit}
        className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto pr-1"
        noValidate
      >
        <ConfigurationLayout title={t("agentUpgrade.nodes")}>
          {allowSelection && (
            <AgentCombobox
              multiple
              onlineOnly
              label={t("agentUpgrade.nodes")}
              placeholder={t("agentUpgrade.selectNodes")}
              value={targets}
              onChange={(ids) => {
                setTargets(ids)
                setInvalid({})
                mutation.reset()
                setOutcome(undefined)
              }}
              fieldError={invalid.targets}
              disabled={locked}
            />
          )}
          {!allowSelection && invalid.targets && (
            <FieldError className="text-ui">{invalid.targets}</FieldError>
          )}
          {targets.length > 0 && (
            <ul
              className="flex min-w-0 flex-col gap-3 text-table"
              aria-label={t("agentUpgrade.nodes")}
            >
              {targets.map((target, index) => {
                const record = records[index]
                const node = record.data?.agent
                const probe = probes[index]
                const connection = node?.connection
                const known = record.isSuccess && !!connection
                const reportedVersion =
                  known &&
                  connection.online &&
                  probe.isSuccess &&
                  probe.data.connection?.sessionId === connection.sessionId
                    ? probe.data.version?.gitVersion
                    : undefined
                const progress = progressByAgent[target]
                const runtimeEnv = runtimeEnvByAgent[target]
                const containerLabel = getContainerLabel(runtimeEnv, t)
                return (
                  <li key={target} className="flex min-w-0 flex-col gap-2">
                    <div className="flex min-w-0 flex-wrap items-center gap-2">
                      <span className="min-w-0 flex-1 wrap-anywhere">
                        {node?.name ||
                          agents.find((agent) => agent.agentId === target)
                            ?.name ||
                          target}
                      </span>
                      {containerLabel && (
                        <Badge variant="outline" className="text-ui">
                          {containerLabel}
                        </Badge>
                      )}
                      {!runtimeEnv?.is_container &&
                        runtimeEnv &&
                        !runtimeEnv.has_service_manager && (
                          <Badge
                            variant="outline"
                            className="border-warning/40 bg-warning/10 text-warning text-ui"
                          >
                            {t("agent.runtime.noServiceManager")}
                          </Badge>
                        )}
                      <span>{reportedVersion || t("common.notReported")}</span>
                      <ResourceStatusBadge
                        status={getAgentConnectionStatus(
                          record.isSuccess ? node : undefined
                        )}
                      />
                    </div>
                    {progress && (
                      <UpgradeProgressRow progress={progress} />
                    )}
                    {!!record.error && (
                      <RequestError
                        error={record.error}
                        onRetry={() => void record.refetch()}
                      />
                    )}
                    {!!probe.error && (
                      <RequestError
                        error={probe.error}
                        onRetry={() => void probe.refetch()}
                      />
                    )}
                  </li>
                )
              })}
            </ul>
          )}
          <FieldDescription className="text-ui">
            {t("agentUpgrade.nodesHint")}
          </FieldDescription>
        </ConfigurationLayout>
        <ConfigurationLayout title={t("agentUpgrade.downloadSettings")}>
          <Field data-disabled={locked}>
            <FieldLabel className="text-ui" htmlFor={`${id}-source`}>
              {t("agentUpgrade.source")}
            </FieldLabel>
            <Select
              value={source}
              onValueChange={(value) => setSource(value ?? "release")}
              disabled={locked}
              items={[
                { value: "release", label: t("agentUpgrade.release") },
                { value: "url", label: t("agentUpgrade.directUrl") },
              ]}
            >
              <SelectTrigger id={`${id}-source`} className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="release">
                    {t("agentUpgrade.release")}
                  </SelectItem>
                  <SelectItem value="url">
                    {t("agentUpgrade.directUrl")}
                  </SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          {source === "release" ? (
            <>
              <Field data-disabled={locked}>
                <div className="flex items-center justify-between gap-2">
                  <FieldLabel className="text-ui" htmlFor={`${id}-versionSelect`}>
                    {t("agentUpgrade.version")}
                  </FieldLabel>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    className="h-6 px-2 text-xs"
                    disabled={locked || refreshingReleases || releasesQuery.isFetching}
                    onClick={() => void refreshReleases()}
                  >
                    <RefreshCwIcon
                      className={`size-3 ${
                        refreshingReleases || releasesQuery.isFetching
                          ? "animate-spin"
                          : ""
                      }`}
                    />
                    {t("agentUpgrade.refreshReleases")}
                  </Button>
                </div>
                <Select
                  value={selectVersionValue}
                  onValueChange={(value) => {
                    if (value === CUSTOM_VERSION_VALUE) {
                      setCustomVersionSelected(true)
                      if (versionDraft === undefined) {
                        setVersionDraft(defaultVersion)
                      }
                    } else if (value) {
                      setCustomVersionSelected(false)
                      setVersionDraft(value)
                    }
                  }}
                  disabled={locked}
                  items={versionSelectItems}
                >
                  <SelectTrigger id={`${id}-versionSelect`} className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      {versionSelectItems.map((item) => (
                        <SelectItem key={item.value} value={item.value}>
                          {item.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
                {releasesQuery.isError && (
                  <FieldDescription className="text-ui text-warning">
                    {t("agentUpgrade.releasesLoadFailed")}
                  </FieldDescription>
                )}
              </Field>
              {selectVersionValue === CUSTOM_VERSION_VALUE &&
                textField(
                  "version",
                  version,
                  (val) => setVersionDraft(val),
                  "latest"
                )}
            </>
          ) : (
            textField(
              "downloadUrl",
              downloadUrl,
              setDownloadUrl,
              "https://example.com/frpp"
            )
          )}
          {source === "release" && (
            <>
              {(() => {
                const matched = !useGithubProxy
                  ? GITHUB_PROXY_DIRECT
                  : customProxySelected
                    ? GITHUB_PROXY_CUSTOM
                    : matchGithubProxyPreset(githubProxy)
                const presetItems = [
                  ...GITHUB_PROXY_PRESETS.map((preset) => ({
                    value: preset.url,
                    label: preset.label,
                  })),
                  {
                    value: GITHUB_PROXY_DIRECT,
                    label: t("agentAccess.githubProxyDirect"),
                  },
                  {
                    value: GITHUB_PROXY_CUSTOM,
                    label: t("agentAccess.githubProxyCustom"),
                  },
                ]
                return (
                  <Field data-disabled={locked}>
                    <FieldLabel
                      className="text-ui"
                      htmlFor={`${id}-githubProxyPreset`}
                    >
                      {t("agentUpgrade.githubProxyPreset")}
                    </FieldLabel>
                    <Select
                      value={matched}
                      onValueChange={(value) => {
                        if (value === GITHUB_PROXY_DIRECT) {
                          setUseGithubProxy(false)
                          setCustomProxySelected(false)
                          setGithubProxy("")
                        } else if (value === GITHUB_PROXY_CUSTOM) {
                          setUseGithubProxy(true)
                          setCustomProxySelected(true)
                        } else if (value) {
                          setUseGithubProxy(true)
                          setCustomProxySelected(false)
                          setGithubProxy(value)
                        }
                      }}
                      disabled={locked}
                      items={presetItems}
                    >
                      <SelectTrigger
                        id={`${id}-githubProxyPreset`}
                        className="w-full"
                      >
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectGroup>
                          {presetItems.map((item) => (
                            <SelectItem key={item.value} value={item.value}>
                              {item.label}
                            </SelectItem>
                          ))}
                        </SelectGroup>
                      </SelectContent>
                    </Select>
                  </Field>
                )
              })()}
              {useGithubProxy &&
                customProxySelected &&
                textField(
                  "githubProxy",
                  githubProxy,
                  setGithubProxy,
                  "https://githubdown.moyefu.cn/"
                )}
            </>
          )}
          {textField(
            "httpProxy",
            httpProxy,
            setHttpProxy,
            "http://127.0.0.1:7890"
          )}
        </ConfigurationLayout>
        <ConfigurationLayout title={t("agentUpgrade.serviceSettings")}>
          {containerTargets.length > 0 && (
            <Alert>
              <InfoIcon />
              <AlertTitle className="text-section">
                {t("agentUpgrade.containerWarningTitle")}
              </AlertTitle>
              <AlertDescription className="text-ui">
                {t("agentUpgrade.containerWarningDesc")}
              </AlertDescription>
            </Alert>
          )}
          {textField(
            "serviceName",
            serviceName,
            setServiceName,
            "frpp-agent-v02"
          )}
          <FieldDescription className="text-ui">
            {t("agentUpgrade.serviceHint")}
          </FieldDescription>
          <FieldGroup className="gap-3">
            <Field orientation="horizontal" data-disabled={locked}>
              <Checkbox
                id={`${id}-backup`}
                checked={backup}
                onCheckedChange={setBackup}
                disabled={locked}
              />
              <FieldLabel className="text-ui" htmlFor={`${id}-backup`}>
                {t("agentUpgrade.backup")}
              </FieldLabel>
            </Field>
            <Field orientation="horizontal" data-disabled={locked}>
              <Checkbox
                id={`${id}-restart`}
                checked={restartService}
                onCheckedChange={(checked) => setRestartServiceDraft(checked)}
                disabled={locked}
              />
              <FieldLabel className="text-ui" htmlFor={`${id}-restart`}>
                {t("agentUpgrade.restartService")}
              </FieldLabel>
            </Field>
          </FieldGroup>
        </ConfigurationLayout>
        {!sessionCurrent && (
          <RequestError error={Error(t("agentUpgrade.sessionChanged"))} />
        )}
        {sessionCurrent && !!mutation.error && (
          <RequestError error={mutation.error} />
        )}
        {outcome && !busy && sessionCurrent && (
          <Alert>
            <InfoIcon />
            <AlertTitle className="text-section">
              {t(
                outcome === "accepted"
                  ? "agentUpgrade.accepted"
                  : "agentUpgrade.uncertain"
              )}
            </AlertTitle>
            <AlertDescription className="text-ui">
              {t(
                outcome === "accepted"
                  ? "agentUpgrade.acceptedHint"
                  : "agentUpgrade.uncertainHint"
              )}
            </AlertDescription>
          </Alert>
        )}
      </form>
      <DialogFooter>
        {targets.length > 0 && (
          <Button
            type="button"
            variant="outline"
            disabled={busy || refreshing || !sessionCurrent}
            onClick={refresh}
          >
            <RefreshCwIcon data-icon="inline-start" />
            {t("agentUpgrade.refreshStatus")}
          </Button>
        )}
        <Button
          type="button"
          variant="outline"
          disabled={busy}
          onClick={() => onOpenChange(false)}
        >
          {t(
            outcome === "accepted"
              ? "agentUpgrade.close"
              : "common.actions.cancel"
          )}
        </Button>
        {(outcome !== "accepted" || canSubmitAgain) && (
          <Button
            type="submit"
            form={id}
            disabled={
              locked ||
              !targets.length ||
              (outcome === "uncertain" && refreshing)
            }
          >
            {busy ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <UploadIcon data-icon="inline-start" />
            )}
            {t(
              outcome === "uncertain" || canSubmitAgain
                ? "agentUpgrade.retryConfirm"
                : "agentUpgrade.confirm"
            )}
          </Button>
        )}
      </DialogFooter>
    </DialogContent>
  )
}

function formatUpgradeBytes(bytes = 0): string {
  if (bytes < 1024) return `${bytes} B`
  const units = ["KiB", "MiB", "GiB"]
  let value = bytes / 1024
  let idx = 0
  while (value >= 1024 && idx < units.length - 1) {
    value /= 1024
    idx++
  }
  return `${value.toFixed(value >= 100 ? 0 : 1)} ${units[idx]}`
}

function phaseToneClass(phase: AgentUpgradePhase): string {
  if (phase === "succeeded") return "text-success border-success/40 bg-success/10"
  if (phase === "failed")
    return "text-destructive border-destructive/40 bg-destructive/10"
  return "text-primary border-primary/30 bg-primary/10"
}

function UpgradeProgressRow({ progress }: { progress: AgentUpgradeProgress }) {
  const { t } = useTranslation()
  const showBar =
    progress.phase === "downloading" ||
    (progress.total_bytes !== undefined &&
      progress.total_bytes > 0 &&
      progress.phase !== "failed")
  const percent =
    progress.percent >= 0 ? Math.min(100, Math.max(0, progress.percent)) : 0
  return (
    <div className="flex min-w-0 flex-col gap-1.5 rounded border border-border/60 bg-muted/30 p-2 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span
          className={`inline-flex items-center rounded border px-1.5 py-0.5 font-medium ${phaseToneClass(progress.phase)}`}
        >
          {t(`agentUpgrade.phases.${progress.phase}`)}
          {progress.phase === "downloading" && progress.percent >= 0
            ? ` ${percent}%`
            : ""}
        </span>
        <span className="text-muted-foreground">
          {progress.phase === "downloading" &&
            progress.downloaded_bytes !== undefined && (
              <>
                {formatUpgradeBytes(progress.downloaded_bytes)}
                {progress.total_bytes
                  ? ` / ${formatUpgradeBytes(progress.total_bytes)}`
                  : ""}
                {progress.speed_bytes_per_sec
                  ? ` · ${formatUpgradeBytes(progress.speed_bytes_per_sec)}/s`
                  : ""}
              </>
            )}
          {progress.phase === "succeeded" &&
            (progress.current_version || progress.target_version) && (
              <>
                {progress.previous_version
                  ? `${progress.previous_version} → `
                  : ""}
                {progress.current_version || progress.target_version}
              </>
            )}
        </span>
      </div>
      {showBar && (
        <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
          <div
            className={`h-full transition-all duration-300 ${
              progress.phase === "succeeded" ? "bg-success" : "bg-primary"
            }`}
            style={{ width: `${progress.percent >= 0 ? percent : 100}%` }}
          />
        </div>
      )}
      {progress.phase === "failed" && progress.error && (
        <p className="text-destructive wrap-anywhere">{progress.error}</p>
      )}
    </div>
  )
}
