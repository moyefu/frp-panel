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
import {
  InfoIcon,
  RefreshCwIcon,
  TriangleAlertIcon,
  UploadIcon,
  XIcon,
} from "lucide-react"
import {
  getAgent,
  getAgentReleases,
  getAgentUpgradeStatus,
  listAgents,
  upgradeAgent,
} from "@/lib/api/agent"
import type {
  AgentUpgradeBinaryType,
  AgentUpgradePhase,
  AgentUpgradeProgress,
} from "@/lib/api/agent"
import { $session, isSessionCurrent } from "@/lib/api/session"
import {
  GetAgentRequest,
  ListAgentsRequest,
  UpgradeAgentRequest,
} from "@/lib/pb/api_agent"
import type { AgentInfo } from "@/lib/pb/types_agent"
import { getAgentConnectionStatus } from "@/lib/agent-connection"
import { getContainerLabel } from "@/lib/agent-runtime"
import {
  MIN_SELF_REPO_UPGRADE_VERSION,
  formatUpgradePhaseLabel,
  isAgentUpgradeIgnored,
  isBatchUpgradeCandidate,
  isLegacyRepoVersion,
  isPrereleaseTagName,
  isSameSemverVersion,
  parseSemver,
  partitionUpgradeReleases,
  resolveUpgradeTargetVersion,
} from "@/lib/version"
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
  SelectLabel,
  SelectSeparator,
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
  const [binaryType, setBinaryType] = useState<AgentUpgradeBinaryType>("auto")
  const [versionDraft, setVersionDraft] = useState<string>()
  const [customVersionSelected, setCustomVersionSelected] = useState(false)
  const [showPrereleases, setShowPrereleases] = useState(
    () => !!initialVersion && isPrereleaseTagName(initialVersion)
  )
  const [refreshingReleases, setRefreshingReleases] = useState(false)
  const [selectingOutdated, setSelectingOutdated] = useState(false)
  const [selectionSummary, setSelectionSummary] = useState<string>()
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
  const [skipSameVersion, setSkipSameVersion] = useState(true)
  const [dispatchedTargets, setDispatchedTargets] = useState<string[]>([])
  const [skippedSameCount, setSkippedSameCount] = useState(0)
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
      return upgradeAgent(request, {
        binaryType: source === "release" ? binaryType : "auto",
      })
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
  const comparisonTargetVersion = resolveUpgradeTargetVersion(
    source === "release" ? version : undefined,
    latestReleaseTag,
    platform.data?.agentReleaseTag
  )
  async function selectOutdatedNodes() {
    if (
      locked ||
      selectingOutdated ||
      !sessionCurrent ||
      !comparisonTargetVersion
    )
      return
    setSelectingOutdated(true)
    setSelectionSummary(undefined)
    try {
      const collected: AgentInfo[] = []
      const maxPages = 5
      const pageSize = 100
      for (let page = 1; page <= maxPages; page++) {
        const res = await listAgents(
          ListAgentsRequest.create({
            page,
            pageSize,
            includeHidden: false,
          })
        )
        if (!isSessionCurrent(sessionOrigin)) return
        collected.push(...res.agents)
        if (
          res.agents.length < pageSize ||
          BigInt(collected.length) >= res.total
        )
          break
      }
      const onlineNodes = collected.filter(
        (agent) => !!agent.connection?.online && !!agent.connection.sessionId
      )
      const ignoredVersions: Record<string, string> = {}
      const onlineIds = onlineNodes.map((agent) => agent.agentId)
      for (let i = 0; i < onlineIds.length; i += 100) {
        try {
          const st = await getAgentUpgradeStatus(onlineIds.slice(i, i + 100))
          if (!isSessionCurrent(sessionOrigin)) return
          Object.assign(ignoredVersions, st.ignoredVersions)
        } catch {
          // Ignore status lookup failures so batch selection remains usable.
        }
      }
      const matched = onlineNodes
        .filter(
          (agent) =>
            isBatchUpgradeCandidate(
              agent.connection?.programVersion,
              comparisonTargetVersion
            ) &&
            !isAgentUpgradeIgnored(
              ignoredVersions[agent.agentId],
              comparisonTargetVersion
            )
        )
        .slice(0, 100)
      const skipped = onlineNodes.filter((agent) =>
        isLegacyRepoVersion(agent.connection?.programVersion)
      ).length
      setTargets(matched.map((agent) => agent.agentId))
      setInvalid({})
      mutation.reset()
      setDispatchedTargets([])
      setSkippedSameCount(0)
      setOutcome(undefined)
      if (matched.length > 0 && skipped > 0) {
        setSelectionSummary(
          t("agentUpgrade.selectOutdatedSelectedWithSkipped", {
            count: matched.length,
            skipped,
            minVersion: MIN_SELF_REPO_UPGRADE_VERSION,
            targetVersion: comparisonTargetVersion,
          })
        )
      } else if (matched.length > 0) {
        setSelectionSummary(
          t("agentUpgrade.selectOutdatedSelected", {
            count: matched.length,
            minVersion: MIN_SELF_REPO_UPGRADE_VERSION,
            targetVersion: comparisonTargetVersion,
          })
        )
      } else if (skipped > 0) {
        setSelectionSummary(
          t("agentUpgrade.selectOutdatedEmptyWithSkipped", {
            skipped,
            minVersion: MIN_SELF_REPO_UPGRADE_VERSION,
            targetVersion: comparisonTargetVersion,
          })
        )
      } else {
        setSelectionSummary(
          t("agentUpgrade.selectOutdatedEmpty", {
            minVersion: MIN_SELF_REPO_UPGRADE_VERSION,
            targetVersion: comparisonTargetVersion,
          })
        )
      }
    } finally {
      if (isSessionCurrent(sessionOrigin)) setSelectingOutdated(false)
    }
  }
  const partitionedReleases = useMemo(
    () =>
      partitionUpgradeReleases(releasesQuery.data?.releases ?? [], {
        latestReleaseTag,
        includePrereleases: showPrereleases,
      }),
    [latestReleaseTag, releasesQuery.data?.releases, showPrereleases]
  )
  const { stableItems, prereleaseItems, customItem, versionSelectItems } =
    useMemo(() => {
      const seen = new Set<string>()
      const stableList: Array<{ value: string; label: string }> = []
      const preList: Array<{ value: string; label: string }> = []

      for (const rel of partitionedReleases.stable) {
        const tag = rel.tag_name.trim()
        if (!tag || seen.has(tag)) continue
        seen.add(tag)
        const label =
          latestReleaseTag && tag === latestReleaseTag
            ? `${tag} (${t("agentUpgrade.latestBadge")})`
            : tag
        stableList.push({ value: tag, label })
      }
      if (!seen.has("latest")) {
        seen.add("latest")
        stableList.push({ value: "latest", label: "latest" })
      }

      if (showPrereleases) {
        for (const rel of partitionedReleases.prereleases) {
          const tag = rel.tag_name.trim()
          if (!tag || seen.has(tag)) continue
          seen.add(tag)
          preList.push({
            value: tag,
            label: `${tag} (${t("agentUpgrade.prereleaseBadge")})`,
          })
        }
      }

      if (initialVersion && !seen.has(initialVersion)) {
        seen.add(initialVersion)
        if (isPrereleaseTagName(initialVersion)) {
          if (showPrereleases) {
            preList.unshift({
              value: initialVersion,
              label: `${initialVersion} (${t("agentUpgrade.prereleaseBadge")})`,
            })
          }
        } else {
          stableList.unshift({ value: initialVersion, label: initialVersion })
        }
      }

      const custom = {
        value: CUSTOM_VERSION_VALUE,
        label: t("agentUpgrade.customVersion"),
      }
      return {
        stableItems: stableList,
        prereleaseItems: preList,
        customItem: custom,
        versionSelectItems: [...stableList, ...preList, custom],
      }
    }, [
      initialVersion,
      latestReleaseTag,
      partitionedReleases.prereleases,
      partitionedReleases.stable,
      showPrereleases,
      t,
    ])
  const selectVersionValue =
    customVersionSelected ||
    !versionSelectItems.some(
      (item) => item.value !== CUSTOM_VERSION_VALUE && item.value === version
    )
      ? CUSTOM_VERSION_VALUE
      : version
  const containerTargets = useMemo(
    () =>
      targets.filter((target) => {
        const env = runtimeEnvByAgent[target]
        return (
          !!env?.is_container &&
          !env.has_service_manager &&
          env.launch_mode !== "direct"
        )
      }),
    [runtimeEnvByAgent, targets]
  )
  const directTargets = useMemo(
    () =>
      targets.filter(
        (target) => runtimeEnvByAgent[target]?.launch_mode === "direct"
      ),
    [runtimeEnvByAgent, targets]
  )
  const allContainerPID1 =
    targets.length > 0 && containerTargets.length === targets.length
  const restartService = restartServiceDraft ?? !allContainerPID1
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
  const activeWaitTargets =
    dispatchedTargets.length > 0 ? dispatchedTargets : targets
  const allTargetsTerminal =
    activeWaitTargets.length > 0 &&
    activeWaitTargets.every((id) => {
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
  const trimmedVersion = version.trim()
  const skipSameVersionActive =
    source === "release" &&
    skipSameVersion &&
    parseSemver(trimmedVersion) !== null
  const knownVersionAt = (index: number): string | undefined => {
    const record = records[index]
    const node = record?.data?.agent
    const probe = probes[index]
    const connection = node?.connection
    if (
      record?.isSuccess &&
      connection?.online &&
      probe?.isSuccess &&
      probe.data.connection?.sessionId === connection.sessionId &&
      probe.data.version?.gitVersion
    ) {
      return probe.data.version.gitVersion
    }
    return connection?.programVersion
  }
  const sameVersionTargetIds = skipSameVersionActive
    ? targets.filter((id, index) => {
        const currentBinaryType = runtimeEnvByAgent[id]?.binary_type
        if (
          binaryType !== "auto" &&
          (currentBinaryType === "agent" ||
            currentBinaryType === "agent-lite" ||
            currentBinaryType === "full") &&
          currentBinaryType !== binaryType
        ) {
          return false
        }
        return isSameSemverVersion(knownVersionAt(index), trimmedVersion)
      })
    : []
  const effectiveTargetCount = targets.length - sameVersionTargetIds.length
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
    const sameVersionSet = new Set(sameVersionTargetIds)
    const dispatchAgents = skipSameVersionActive
      ? targetAgents.filter((agent) => !sameVersionSet.has(agent.agentId))
      : targetAgents
    if (dispatchAgents.length === 0) {
      setInvalid({
        targets: t("agentUpgrade.allSameVersionSkipped", {
          version: trimmedVersion,
        }),
      })
      return
    }
    const dispatchIds = [...new Set(dispatchAgents.map((a) => a.agentId))]
    setDispatchedTargets(dispatchIds)
    setSkippedSameCount(targetAgents.length - dispatchAgents.length)
    mutation.mutate({
      targetAgents: dispatchAgents,
      request: UpgradeAgentRequest.create({
        agentIds: dispatchIds,
        version: source === "release" ? trimmedVersion || "latest" : undefined,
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
            <div className="flex flex-col gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={
                    locked || selectingOutdated || !comparisonTargetVersion
                  }
                  onClick={() => void selectOutdatedNodes()}
                >
                  {selectingOutdated ? (
                    <Spinner data-icon="inline-start" />
                  ) : (
                    <UploadIcon data-icon="inline-start" />
                  )}
                  {t("agentUpgrade.selectOutdatedAction")}
                  {comparisonTargetVersion
                    ? ` ${t("agentUpgrade.selectOutdatedRange", {
                        minVersion: MIN_SELF_REPO_UPGRADE_VERSION,
                        targetVersion: comparisonTargetVersion,
                      })}`
                    : ""}
                </Button>
                {targets.length > 0 && (
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    disabled={locked || selectingOutdated}
                    onClick={() => {
                      setTargets([])
                      setSelectionSummary(undefined)
                      setInvalid({})
                      mutation.reset()
                      setDispatchedTargets([])
                      setSkippedSameCount(0)
                      setOutcome(undefined)
                    }}
                  >
                    {t("agentUpgrade.clearSelection")}
                  </Button>
                )}
              </div>
              {selectionSummary && (
                <FieldDescription className="rounded border border-blue-500/35 border-l-4 border-l-blue-500 bg-blue-50/80 px-2.5 py-1.5 text-ui font-medium text-blue-900 dark:bg-blue-950/30 dark:text-blue-200">
                  {selectionSummary}
                </FieldDescription>
              )}
              <AgentCombobox
                multiple
                onlineOnly
                label={t("agentUpgrade.nodes")}
                placeholder={t("agentUpgrade.selectNodes")}
                value={targets}
                onChange={(ids) => {
                  setTargets(ids)
                  setSelectionSummary(undefined)
                  setInvalid({})
                  mutation.reset()
                  setDispatchedTargets([])
                  setSkippedSameCount(0)
                  setOutcome(undefined)
                }}
                fieldError={invalid.targets}
                disabled={locked}
              />
            </div>
          )}
          {!allowSelection && invalid.targets && (
            <FieldError className="text-ui">{invalid.targets}</FieldError>
          )}
          {targets.length > 0 &&
            (() => {
              const targetItems = targets.map((target, index) => {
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
                const displayName =
                  node?.name ||
                  agents.find((agent) => agent.agentId === target)?.name ||
                  target
                const displayVersion =
                  reportedVersion || connection?.programVersion
                const progress = progressByAgent[target]
                const runtimeEnv = runtimeEnvByAgent[target]
                const containerLabel = getContainerLabel(runtimeEnv, t)
                const status = getAgentConnectionStatus(
                  record.isSuccess ? node : undefined
                )
                return {
                  target,
                  record,
                  node,
                  probe,
                  displayName,
                  displayVersion,
                  online: !!connection?.online,
                  status,
                  progress,
                  runtimeEnv,
                  containerLabel,
                }
              })

              if (!allowSelection && targetItems.length === 1) {
                const item = targetItems[0]
                return (
                  <ul
                    className="flex min-w-0 flex-col gap-3 text-table"
                    aria-label={t("agentUpgrade.nodes")}
                  >
                    <li className="flex min-w-0 flex-col gap-2">
                      <div className="flex min-w-0 flex-wrap items-center gap-2">
                        <span className="min-w-0 flex-1 wrap-anywhere">
                          {item.displayName}
                        </span>
                        {item.containerLabel && (
                          <Badge variant="outline" className="text-ui">
                            {item.containerLabel}
                          </Badge>
                        )}
                        {(item.runtimeEnv?.binary_type === "agent" ||
                          item.runtimeEnv?.binary_type === "agent-lite" ||
                          item.runtimeEnv?.binary_type === "full") && (
                          <Badge variant="secondary" className="text-ui">
                            {t(
                              item.runtimeEnv.binary_type === "agent-lite"
                                ? "agent.runtime.binaryAgentLite"
                                : item.runtimeEnv.binary_type === "agent"
                                  ? "agent.runtime.binaryAgent"
                                  : "agent.runtime.binaryFull"
                            )}
                          </Badge>
                        )}
                        {item.runtimeEnv?.launch_mode === "direct" && (
                          <Badge variant="outline" className="text-ui">
                            {t("agent.runtime.directProcess")}
                          </Badge>
                        )}
                        {!item.runtimeEnv?.is_container &&
                          item.runtimeEnv &&
                          !item.runtimeEnv.has_service_manager &&
                          item.runtimeEnv.launch_mode !== "direct" && (
                            <Badge
                              variant="outline"
                              className="border-warning/40 bg-warning/10 text-warning text-ui"
                            >
                              {t("agent.runtime.noServiceManager")}
                            </Badge>
                          )}
                        <span>
                          {item.displayVersion || t("common.notReported")}
                        </span>
                        <ResourceStatusBadge status={item.status} />
                      </div>
                      {item.progress && (
                        <UpgradeProgressRow progress={item.progress} />
                      )}
                      {!!item.record.error && (
                        <RequestError
                          error={item.record.error}
                          onRetry={() => void item.record.refetch()}
                        />
                      )}
                      {!!item.probe.error && (
                        <RequestError
                          error={item.probe.error}
                          onRetry={() => void item.probe.refetch()}
                        />
                      )}
                    </li>
                  </ul>
                )
              }

              const detailItems = targetItems.filter(
                (item) =>
                  item.progress?.phase === "downloading" ||
                  item.progress?.phase === "failed" ||
                  !!item.record.error ||
                  !!item.probe.error
              )
              return (
                <div className="flex min-w-0 flex-col gap-2">
                  <ul
                    className="flex max-h-36 min-w-0 flex-wrap gap-1.5 overflow-y-auto py-0.5"
                    aria-label={t("agentUpgrade.nodes")}
                  >
                    {targetItems.map((item) => {
                      const titleParts = [
                        item.displayName,
                        item.displayVersion || t("common.notReported"),
                        t(item.status.labelKey),
                      ]
                      if (item.containerLabel)
                        titleParts.push(item.containerLabel)
                      if (item.progress?.error)
                        titleParts.push(item.progress.error)
                      return (
                        <li
                          key={item.target}
                          title={titleParts.join(" · ")}
                          className="inline-flex max-w-full items-center gap-1.5 rounded-full border border-border/70 bg-muted/30 px-2.5 py-1 text-xs"
                        >
                          <span
                            aria-hidden="true"
                            className={`size-1.5 shrink-0 rounded-full ${
                              item.online
                                ? "bg-success"
                                : "bg-muted-foreground"
                            }`}
                          />
                          <span className="max-w-36 truncate font-medium">
                            {item.displayName}
                          </span>
                          <span className="shrink-0 font-mono text-[11px] text-muted-foreground">
                            {item.displayVersion || "—"}
                          </span>
                          {item.containerLabel && (
                            <span className="shrink-0 rounded-full border border-border/70 px-1.5 py-0 text-[10px] text-muted-foreground">
                              {item.containerLabel}
                            </span>
                          )}
                          {(item.runtimeEnv?.binary_type === "agent" ||
                            item.runtimeEnv?.binary_type === "agent-lite" ||
                            item.runtimeEnv?.binary_type === "full") && (
                            <span className="shrink-0 rounded-full border border-border/70 bg-background px-1.5 py-0 text-[10px] text-muted-foreground">
                              {t(
                                item.runtimeEnv.binary_type === "agent-lite"
                                  ? "agent.runtime.binaryAgentLite"
                                  : item.runtimeEnv.binary_type === "agent"
                                    ? "agent.runtime.binaryAgent"
                                    : "agent.runtime.binaryFull"
                              )}
                            </span>
                          )}
                          {item.runtimeEnv?.launch_mode === "direct" && (
                            <span className="shrink-0 rounded-full border border-border/70 bg-background px-1.5 py-0 text-[10px] text-muted-foreground">
                              {t("agent.runtime.directProcess")}
                            </span>
                          )}
                          {!item.runtimeEnv?.is_container &&
                            item.runtimeEnv &&
                            !item.runtimeEnv.has_service_manager &&
                            item.runtimeEnv.launch_mode !== "direct" && (
                              <span className="shrink-0 rounded-full border border-warning/40 bg-warning/10 px-1.5 py-0 text-[10px] text-warning">
                                {t("agent.runtime.noServiceManager")}
                              </span>
                            )}
                          {item.progress && (
                            <span
                              className={`shrink-0 rounded-full border px-1.5 py-0 text-[10px] font-medium ${phaseToneClass(item.progress.phase)}`}
                            >
                              {formatUpgradePhaseLabel(
                                t(`agentUpgrade.phases.${item.progress.phase}`),
                                item.progress.target_version,
                                item.progress.percent,
                                item.progress.phase === "downloading"
                              )}
                            </span>
                          )}
                          {allowSelection && !locked && (
                            <button
                              type="button"
                              aria-label={t("common.actions.delete")}
                              className="inline-flex size-4 shrink-0 cursor-pointer items-center justify-center rounded-full text-muted-foreground hover:bg-muted hover:text-foreground"
                              onClick={() => {
                                setTargets((prev) =>
                                  prev.filter((id) => id !== item.target)
                                )
                                setSelectionSummary(undefined)
                                setInvalid({})
                                mutation.reset()
                                setDispatchedTargets([])
                                setSkippedSameCount(0)
                                setOutcome(undefined)
                              }}
                            >
                              <XIcon className="size-3" />
                            </button>
                          )}
                        </li>
                      )
                    })}
                  </ul>
                  {detailItems.length > 0 && (
                    <div className="flex max-h-44 flex-col gap-2 overflow-y-auto pr-1">
                      {detailItems.map((item) => (
                        <div
                          key={item.target}
                          className="flex min-w-0 flex-col gap-1"
                        >
                          <div className="truncate text-xs font-medium text-muted-foreground">
                            {item.displayName}
                          </div>
                          {item.progress &&
                            (item.progress.phase === "downloading" ||
                              item.progress.phase === "failed") && (
                              <UpgradeProgressRow progress={item.progress} />
                            )}
                          {!!item.record.error && (
                            <RequestError
                              error={item.record.error}
                              onRetry={() => void item.record.refetch()}
                            />
                          )}
                          {!!item.probe.error && (
                            <RequestError
                              error={item.probe.error}
                              onRetry={() => void item.probe.refetch()}
                            />
                          )}
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )
            })()}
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
                      <SelectLabel>{t("agentUpgrade.stableGroup")}</SelectLabel>
                      {stableItems.map((item) => (
                        <SelectItem key={item.value} value={item.value}>
                          {item.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                    {prereleaseItems.length > 0 && (
                      <>
                        <SelectSeparator />
                        <SelectGroup>
                          <SelectLabel>
                            {t("agentUpgrade.prereleaseGroup")}
                          </SelectLabel>
                          {prereleaseItems.map((item) => (
                            <SelectItem key={item.value} value={item.value}>
                              {item.label}
                            </SelectItem>
                          ))}
                        </SelectGroup>
                      </>
                    )}
                    <SelectSeparator />
                    <SelectGroup>
                      <SelectItem value={customItem.value}>
                        {customItem.label}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
                {(partitionedReleases.availablePrereleaseCount > 0 ||
                  showPrereleases) && (
                  <Field orientation="horizontal" data-disabled={locked}>
                    <Checkbox
                      id={`${id}-showPrereleases`}
                      checked={showPrereleases}
                      onCheckedChange={(checked) => {
                        const next = checked === true
                        setShowPrereleases(next)
                        if (
                          !next &&
                          !customVersionSelected &&
                          !stableItems.some((item) => item.value === version)
                        ) {
                          setVersionDraft(undefined)
                        }
                      }}
                      disabled={locked}
                    />
                    <FieldLabel
                      className="text-ui font-normal text-muted-foreground"
                      htmlFor={`${id}-showPrereleases`}
                    >
                      {t("agentUpgrade.showPrereleases", {
                        count: partitionedReleases.availablePrereleaseCount,
                      })}
                    </FieldLabel>
                  </Field>
                )}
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
                const binaryItems: Array<{
                  value: AgentUpgradeBinaryType
                  label: string
                }> = [
                  { value: "auto", label: t("agentUpgrade.binaryTypeAuto") },
                  { value: "agent", label: t("agentUpgrade.binaryTypeAgent") },
                  {
                    value: "agent-lite",
                    label: t("agentUpgrade.binaryTypeAgentLite"),
                  },
                  { value: "full", label: t("agentUpgrade.binaryTypeFull") },
                ]
                return (
                  <Field data-disabled={locked}>
                    <FieldLabel
                      className="text-ui"
                      htmlFor={`${id}-binaryType`}
                    >
                      {t("agentUpgrade.binaryType")}
                    </FieldLabel>
                    <Select
                      value={binaryType}
                      onValueChange={(value) => {
                        if (
                          value === "auto" ||
                          value === "agent" ||
                          value === "agent-lite" ||
                          value === "full"
                        ) {
                          setBinaryType(value)
                        }
                      }}
                      disabled={locked}
                      items={binaryItems}
                    >
                      <SelectTrigger id={`${id}-binaryType`} className="w-full">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectGroup>
                          {binaryItems.map((item) => (
                            <SelectItem key={item.value} value={item.value}>
                              {item.label}
                            </SelectItem>
                          ))}
                        </SelectGroup>
                      </SelectContent>
                    </Select>
                    <FieldDescription className="text-ui">
                      {t("agentUpgrade.binaryTypeHint")}
                    </FieldDescription>
                  </Field>
                )
              })()}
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
            <Alert variant="warning">
              <TriangleAlertIcon />
              <AlertTitle className="text-section font-semibold">
                {t("agentUpgrade.containerWarningTitle")}
              </AlertTitle>
              <AlertDescription className="text-ui">
                {t("agentUpgrade.containerWarningDesc")}
              </AlertDescription>
            </Alert>
          )}
          {directTargets.length > 0 && (
            <Alert variant="info">
              <InfoIcon />
              <AlertDescription className="text-ui">
                {t("agentUpgrade.directRestartHint")}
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
            {source === "release" && (
              <div className="flex flex-col gap-1.5">
                <Field orientation="horizontal" data-disabled={locked}>
                  <Checkbox
                    id={`${id}-skipSameVersion`}
                    checked={skipSameVersion}
                    onCheckedChange={setSkipSameVersion}
                    disabled={locked}
                  />
                  <FieldLabel
                    className="text-ui"
                    htmlFor={`${id}-skipSameVersion`}
                  >
                    {t("agentUpgrade.skipSameVersion")}
                  </FieldLabel>
                </Field>
                {skipSameVersion && parseSemver(trimmedVersion) === null && (
                  <FieldDescription className="text-ui">
                    {t("agentUpgrade.skipSameVersionTagOnlyHint")}
                  </FieldDescription>
                )}
                {skipSameVersionActive &&
                  sameVersionTargetIds.length > 0 &&
                  effectiveTargetCount > 0 && (
                    <FieldDescription className="rounded border border-blue-500/35 border-l-4 border-l-blue-500 bg-blue-50/80 px-2.5 py-1.5 text-ui font-medium text-blue-900 dark:bg-blue-950/30 dark:text-blue-200">
                      {t("agentUpgrade.skipSameVersionPreview", {
                        skipped: sameVersionTargetIds.length,
                        version: trimmedVersion,
                        remaining: effectiveTargetCount,
                      })}
                    </FieldDescription>
                  )}
                {skipSameVersionActive &&
                  sameVersionTargetIds.length > 0 &&
                  effectiveTargetCount === 0 && (
                    <FieldDescription className="rounded border border-amber-500/40 border-l-4 border-l-amber-500 bg-amber-50/80 px-2.5 py-1.5 text-ui font-medium text-amber-900 dark:bg-amber-950/30 dark:text-amber-200">
                      {t("agentUpgrade.skipSameVersionAllMatchHint", {
                        version: trimmedVersion,
                      })}
                    </FieldDescription>
                  )}
              </div>
            )}
          </FieldGroup>
        </ConfigurationLayout>
        {!sessionCurrent && (
          <RequestError error={Error(t("agentUpgrade.sessionChanged"))} />
        )}
        {sessionCurrent && !!mutation.error && (
          <RequestError error={mutation.error} />
        )}
        {outcome && !busy && sessionCurrent && (
          <Alert variant={outcome === "accepted" ? "info" : "warning"}>
            {outcome === "accepted" ? <InfoIcon /> : <TriangleAlertIcon />}
            <AlertTitle className="text-section font-semibold">
              {t(
                outcome === "accepted"
                  ? "agentUpgrade.accepted"
                  : "agentUpgrade.uncertain"
              )}
            </AlertTitle>
            <AlertDescription className="text-ui">
              {outcome === "accepted"
                ? skippedSameCount > 0
                  ? t("agentUpgrade.acceptedWithSkippedHint", {
                      skipped: skippedSameCount,
                      version: trimmedVersion,
                    })
                  : t("agentUpgrade.acceptedHint")
                : t("agentUpgrade.uncertainHint")}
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
          {formatUpgradePhaseLabel(
            t(`agentUpgrade.phases.${progress.phase}`),
            progress.target_version,
            percent,
            progress.phase === "downloading" && progress.percent >= 0
          )}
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
