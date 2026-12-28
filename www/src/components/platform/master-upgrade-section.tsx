import { useEffect, useId, useMemo, useState } from "react"
import type { FormEvent } from "react"
import { useStore } from "@nanostores/react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"
import {
  CheckCircle2Icon,
  RefreshCwIcon,
  TriangleAlertIcon,
  UploadIcon,
} from "lucide-react"
import { getAgentReleases } from "@/lib/api/agent"
import type {
  AgentRuntimeEnv,
  AgentUpgradeProgress,
  GithubReleaseInfo,
} from "@/lib/api/agent"
import { upgradeMaster } from "@/lib/api/platform"
import {
  GITHUB_PROXY_CUSTOM,
  GITHUB_PROXY_DIRECT,
  GITHUB_PROXY_PRESETS,
  matchGithubProxyPreset,
} from "@/lib/agent-install"
import { getOSLabel, getRuntimeSummary } from "@/lib/agent-runtime"
import {
  $connectionPreferences,
  resolveConnectionPreferences,
} from "@/lib/connection-preferences"
import { agentReleasesOptions } from "@/lib/query/agent"
import { masterUpgradeStatusOptions, platformOptions } from "@/lib/query/platform"
import { usePageVisible } from "@/lib/query/visibility"
import {
  formatUpgradePhaseLabel,
  isAgentUpgradeAvailable,
  isPrereleaseTagName,
  partitionUpgradeReleases,
} from "@/lib/version"
import { ConfigurationLayout } from "@/components/base/configuration-layout"
import { CopyButton } from "@/components/base/copy-button"
import { RequestError } from "@/components/base/request-error"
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

const CUSTOM_VERSION_VALUE = "__custom__"
const ACTIVE_PHASES = new Set<AgentUpgradeProgress["phase"]>([
  "dispatched",
  "starting",
  "downloading",
  "staging",
  "verifying",
  "replacing",
  "restarting",
])

function isActiveProgress(p?: AgentUpgradeProgress): boolean {
  return !!p && ACTIVE_PHASES.has(p.phase)
}

function isValidHttpUrl(value: string): boolean {
  try {
    const parsed = new URL(value)
    return (
      (parsed.protocol === "http:" || parsed.protocol === "https:") &&
      !!parsed.host
    )
  } catch {
    return false
  }
}

function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return "0 B"
  const units = ["B", "KiB", "MiB", "GiB"]
  let val = bytes
  let idx = 0
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024
    idx++
  }
  return `${val >= 10 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`
}

export function MasterUpgradeSection() {
  const { t } = useTranslation()
  const visible = usePageVisible()
  const client = useQueryClient()
  const [dialogOpen, setDialogOpen] = useState(false)
  const [awaitingRestart, setAwaitingRestart] = useState<{
    previousVersion: string
    targetVersion: string
  }>()
  const [pollUntilSettled, setPollUntilSettled] = useState(false)

  const statusQuery = useQuery({
    ...masterUpgradeStatusOptions(visible),
    refetchInterval: (query) => {
      if (!visible) return false
      const p = query.state.data?.progress
      const curVer = query.state.data?.version
      const stillWaiting =
        !!awaitingRestart &&
        p?.phase !== "failed" &&
        p?.phase !== "succeeded" &&
        (!curVer || curVer === awaitingRestart.previousVersion)
      const shouldPoll =
        isActiveProgress(p) ||
        stillWaiting ||
        (pollUntilSettled && p?.phase !== "failed" && p?.phase !== "succeeded")
      return shouldPoll ? 1500 : false
    },
  })
  const releasesQuery = useQuery(agentReleasesOptions(visible))

  const status = statusQuery.data
  const runtimeEnv = status?.runtime_env
  const progress = status?.progress
  const active = isActiveProgress(progress)
  const latestVersion = releasesQuery.data?.latest_version
  const hasUpdate = isAgentUpgradeAvailable(status?.version, latestVersion)
  const isContainer = !!runtimeEnv?.is_container
  const osLabel = getOSLabel(runtimeEnv) || status?.platform || ""
  const dockerPullTag = latestVersion || "latest"
  const dockerPullCmd = `docker pull ghcr.io/moyefu/frp-panel:${dockerPullTag}`

  const reconnectedVersion =
    awaitingRestart &&
    status?.version &&
    status.version !== awaitingRestart.previousVersion
      ? status.version
      : undefined
  const stillAwaitingRestart =
    !!awaitingRestart &&
    !reconnectedVersion &&
    progress?.phase !== "failed" &&
    progress?.phase !== "succeeded"

  useEffect(() => {
    if (reconnectedVersion) {
      void client.invalidateQueries({ queryKey: ["platform"] })
    }
  }, [client, reconnectedVersion])

  const phaseLabel = progress
    ? formatUpgradePhaseLabel(
        t(`agentUpgrade.phases.${progress.phase}`),
        progress.target_version,
        progress.percent,
        progress.phase === "downloading"
      )
    : undefined

  return (
    <ConfigurationLayout title={t("masterUpgrade.title")}>
      <div className="flex min-w-0 flex-col gap-3">
        {statusQuery.isError && !stillAwaitingRestart && (
          <RequestError
            error={statusQuery.error}
            onRetry={() => void statusQuery.refetch()}
          />
        )}

        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 flex-wrap items-center gap-2 text-ui">
            <span className="text-muted-foreground">
              {t("masterUpgrade.currentVersion")}:
            </span>
            <Badge variant="outline" className="font-mono">
              {status?.version || "—"}
            </Badge>
            {osLabel && <Badge variant="secondary">{osLabel}</Badge>}
            {runtimeEnv && (
              <Badge variant="outline">
                {getRuntimeSummary(runtimeEnv, t)}
              </Badge>
            )}
            {hasUpdate && latestVersion && (
              <Badge
                variant="outline"
                className={
                  isContainer
                    ? "border-amber-500/40 bg-amber-500/10 text-amber-800 dark:text-amber-200"
                    : "border-primary/40 bg-primary/10 text-primary"
                }
              >
                {t(
                  isContainer
                    ? "masterUpgrade.imageUpdateAvailable"
                    : "masterUpgrade.updateAvailable",
                  { version: latestVersion }
                )}
              </Badge>
            )}
            {status?.version && latestVersion && !hasUpdate && (
              <span className="text-xs text-muted-foreground">
                {t("masterUpgrade.upToDate")}
              </span>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={statusQuery.isFetching || releasesQuery.isFetching}
              onClick={() => {
                void statusQuery.refetch()
                void releasesQuery.refetch()
              }}
            >
              <RefreshCwIcon data-icon="inline-start" />
              {t("common.actions.refresh")}
            </Button>
            {!isContainer && (
              <Button
                type="button"
                size="sm"
                disabled={!status || active || stillAwaitingRestart}
                onClick={() => {
                  setAwaitingRestart(undefined)
                  setDialogOpen(true)
                }}
              >
                <UploadIcon data-icon="inline-start" />
                {t("masterUpgrade.action")}
              </Button>
            )}
          </div>
        </div>

        {isContainer && (
          <Alert variant="warning">
            <TriangleAlertIcon />
            <AlertTitle>{t("masterUpgrade.containerBlockedTitle")}</AlertTitle>
            <AlertDescription className="flex flex-col gap-2">
              <span>{t("masterUpgrade.containerBlockedDesc")}</span>
              <div className="flex items-center gap-2 rounded border border-border/70 bg-background/80 px-3 py-1.5 font-mono text-xs">
                <code className="min-w-0 flex-1 break-all">{dockerPullCmd}</code>
                <CopyButton
                  value={dockerPullCmd}
                  label={t("masterUpgrade.copyDockerCmd")}
                />
              </div>
            </AlertDescription>
          </Alert>
        )}

        {stillAwaitingRestart && statusQuery.isError && (
          <Alert variant="info">
            <Spinner />
            <AlertTitle>{t("masterUpgrade.restartingTitle")}</AlertTitle>
            <AlertDescription>
              {t("masterUpgrade.restartingDesc", {
                version: awaitingRestart.targetVersion,
              })}
            </AlertDescription>
          </Alert>
        )}

        {reconnectedVersion && !active && !stillAwaitingRestart && (
          <Alert variant="success">
            <CheckCircle2Icon />
            <AlertTitle>{t("masterUpgrade.reconnectedTitle")}</AlertTitle>
            <AlertDescription>
              {t("masterUpgrade.reconnectedDesc", {
                version: reconnectedVersion,
              })}
            </AlertDescription>
          </Alert>
        )}

        {progress && !(reconnectedVersion && progress.phase === "succeeded") && (
          <div className="flex flex-col gap-2 rounded border border-border/70 bg-muted/20 p-3 text-ui">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                {active && <Spinner className="size-3.5" />}
                <Badge
                  variant="outline"
                  className={
                    progress.phase === "failed"
                      ? "border-destructive/40 bg-destructive/10 text-destructive"
                      : progress.phase === "succeeded"
                        ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
                        : "border-primary/40 bg-primary/10 text-primary"
                  }
                >
                  {phaseLabel}
                </Badge>
              </div>
              {progress.phase === "downloading" &&
                (progress.total_bytes ?? 0) > 0 && (
                  <span className="font-mono text-xs text-muted-foreground">
                    {formatBytes(progress.downloaded_bytes)} /{" "}
                    {formatBytes(progress.total_bytes)}
                    {(progress.speed_bytes_per_sec ?? 0) > 0
                      ? ` · ${formatBytes(progress.speed_bytes_per_sec)}/s`
                      : ""}
                  </span>
                )}
            </div>
            {progress.phase === "downloading" && (
              <div className="h-1.5 w-full overflow-hidden rounded bg-muted">
                <div
                  className="h-full bg-primary transition-all"
                  style={{
                    width: `${Math.min(100, Math.max(0, progress.percent))}%`,
                  }}
                />
              </div>
            )}
            {progress.error && (
              <p className="font-mono text-xs break-words text-destructive">
                {progress.error}
              </p>
            )}
          </div>
        )}
      </div>

      <Dialog
        open={dialogOpen}
        onOpenChange={(open) => {
          setDialogOpen(open)
        }}
      >
        {dialogOpen && status && (
          <MasterUpgradeFormDialog
            currentVersion={status.version}
            defaultServiceName={status.default_service_name}
            runtimeEnv={status.runtime_env}
            latestVersion={latestVersion}
            releases={releasesQuery.data?.releases ?? []}
            releasesError={releasesQuery.isError}
            onStarted={(targetVersion, restartService) => {
              setDialogOpen(false)
              setPollUntilSettled(true)
              if (restartService) {
                setAwaitingRestart({
                  previousVersion: status.version,
                  targetVersion,
                })
              }
              void statusQuery.refetch()
            }}
            onCancel={() => setDialogOpen(false)}
          />
        )}
      </Dialog>
    </ConfigurationLayout>
  )
}

function MasterUpgradeFormDialog({
  currentVersion,
  defaultServiceName,
  runtimeEnv,
  latestVersion,
  releases,
  releasesError,
  onStarted,
  onCancel,
}: {
  currentVersion: string
  defaultServiceName: string
  runtimeEnv: AgentRuntimeEnv
  latestVersion?: string
  releases: GithubReleaseInfo[]
  releasesError: boolean
  onStarted: (targetVersion: string, restartService: boolean) => void
  onCancel: () => void
}) {
  const { t } = useTranslation()
  const id = useId()
  const client = useQueryClient()
  const preferences = useStore($connectionPreferences)
  const platform = useQuery(platformOptions)
  const proxyDefault = preferences.useServerGithubProxy
    ? resolveConnectionPreferences(platform.data).githubProxyUrl
    : preferences.githubProxyUrl

  const defaultVersion = latestVersion || "latest"
  const [source, setSource] = useState<"release" | "url">("release")
  const [versionDraft, setVersionDraft] = useState<string>()
  const [customVersionSelected, setCustomVersionSelected] = useState(false)
  const [showPrereleases, setShowPrereleases] = useState(false)
  const [refreshingReleases, setRefreshingReleases] = useState(false)
  const [downloadUrl, setDownloadUrl] = useState("")
  const [useGithubProxy, setUseGithubProxy] = useState(true)
  const [githubProxyDraft, setGithubProxyDraft] = useState<string>()
  const githubProxy = githubProxyDraft ?? proxyDefault
  const [customProxySelected, setCustomProxySelected] = useState(
    () => matchGithubProxyPreset(proxyDefault) === GITHUB_PROXY_CUSTOM
  )
  const [httpProxy, setHttpProxy] = useState("")
  const [serviceName, setServiceName] = useState(
    defaultServiceName || "frpp-master-v02"
  )
  const [backup, setBackup] = useState(true)
  const canRestartLinux =
    runtimeEnv.os !== "linux" || runtimeEnv.has_service_manager
  const [restartService, setRestartService] = useState(
    () => runtimeEnv.has_service_manager
  )
  const [errors, setErrors] = useState<Record<string, string>>({})

  const version = versionDraft ?? defaultVersion
  const partitioned = useMemo(
    () =>
      partitionUpgradeReleases(releases, {
        latestReleaseTag: latestVersion,
        includePrereleases: showPrereleases,
      }),
    [latestVersion, releases, showPrereleases]
  )
  const { stableItems, prereleaseItems, customItem, versionSelectItems } =
    useMemo(() => {
      const seen = new Set<string>()
      const stableList: Array<{ value: string; label: string }> = []
      const preList: Array<{ value: string; label: string }> = []
      for (const rel of partitioned.stable) {
        const tag = rel.tag_name.trim()
        if (!tag || seen.has(tag)) continue
        seen.add(tag)
        stableList.push({
          value: tag,
          label:
            latestVersion && tag === latestVersion
              ? `${tag} (${t("agentUpgrade.latestBadge")})`
              : tag,
        })
      }
      if (!seen.has("latest")) {
        seen.add("latest")
        stableList.push({ value: "latest", label: "latest" })
      }
      if (showPrereleases) {
        for (const rel of partitioned.prereleases) {
          const tag = rel.tag_name.trim()
          if (!tag || seen.has(tag)) continue
          seen.add(tag)
          preList.push({
            value: tag,
            label: `${tag} (${t("agentUpgrade.prereleaseBadge")})`,
          })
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
    }, [latestVersion, partitioned.prereleases, partitioned.stable, showPrereleases, t])

  const selectVersionValue =
    customVersionSelected ||
    !versionSelectItems.some(
      (item) => item.value !== CUSTOM_VERSION_VALUE && item.value === version
    )
      ? CUSTOM_VERSION_VALUE
      : version

  const matchedProxyPreset = !useGithubProxy
    ? GITHUB_PROXY_DIRECT
    : customProxySelected
      ? GITHUB_PROXY_CUSTOM
      : matchGithubProxyPreset(githubProxy)
  const proxyPresetItems = [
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

  const mutation = useMutation({
    retry: false,
    mutationFn: () =>
      upgradeMaster({
        version: source === "release" ? version.trim() || "latest" : undefined,
        download_url: source === "url" ? downloadUrl.trim() : undefined,
        use_github_proxy: source === "release" ? useGithubProxy : false,
        github_proxy:
          source === "release" && useGithubProxy
            ? githubProxy.trim() || undefined
            : undefined,
        http_proxy: httpProxy.trim() || undefined,
        service_name: restartService ? serviceName.trim() : "",
        backup,
        restart_service: restartService,
      }),
    onSuccess: () => {
      onStarted(
        source === "release" ? version.trim() || "latest" : downloadUrl.trim(),
        restartService
      )
    },
  })

  async function refreshReleases() {
    if (refreshingReleases) return
    setRefreshingReleases(true)
    try {
      const fresh = await getAgentReleases(true)
      client.setQueryData(["agents", "releases"], fresh)
    } finally {
      setRefreshingReleases(false)
    }
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    event.stopPropagation()
    if (mutation.isPending) return
    const next: Record<string, string> = {}
    if (source === "url") {
      if (!downloadUrl.trim() || !isValidHttpUrl(downloadUrl.trim())) {
        next.downloadUrl = t("masterUpgrade.invalidUrl")
      }
    } else if (
      useGithubProxy &&
      githubProxy.trim() &&
      !isValidHttpUrl(githubProxy.trim())
    ) {
      next.githubProxy = t("masterUpgrade.invalidUrl")
    }
    if (httpProxy.trim() && !isValidHttpUrl(httpProxy.trim())) {
      next.httpProxy = t("masterUpgrade.invalidUrl")
    }
    setErrors(next)
    if (Object.keys(next).length > 0) return
    mutation.mutate()
  }

  return (
    <DialogContent
      className="text-body sm:max-w-lg"
      showCloseButton={!mutation.isPending}
    >
      <DialogHeader>
        <DialogTitle className="text-section">
          {t("masterUpgrade.dialogTitle")}
        </DialogTitle>
        <DialogDescription className="text-ui">
          {t("masterUpgrade.dialogDesc", { version: currentVersion || "—" })}
        </DialogDescription>
      </DialogHeader>
      <form
        id={id}
        onSubmit={handleSubmit}
        className="flex min-w-0 flex-col gap-4"
        noValidate
      >
        <Field data-disabled={mutation.isPending}>
          <FieldLabel className="text-ui" htmlFor={`${id}-source`}>
            {t("agentUpgrade.source")}
          </FieldLabel>
          <Select
            value={source}
            onValueChange={(value) => {
              if (value === "release" || value === "url") setSource(value)
            }}
            disabled={mutation.isPending}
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
            <Field data-disabled={mutation.isPending}>
              <div className="flex items-center justify-between gap-2">
                <FieldLabel className="text-ui" htmlFor={`${id}-version`}>
                  {t("agentUpgrade.version")}
                </FieldLabel>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="h-6 px-2 text-xs"
                  disabled={mutation.isPending || refreshingReleases}
                  onClick={() => void refreshReleases()}
                >
                  <RefreshCwIcon
                    className={`size-3 ${refreshingReleases ? "animate-spin" : ""}`}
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
                disabled={mutation.isPending}
                items={versionSelectItems}
              >
                <SelectTrigger id={`${id}-version`} className="w-full">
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
              {(partitioned.availablePrereleaseCount > 0 || showPrereleases) && (
                <Field orientation="horizontal" data-disabled={mutation.isPending}>
                  <Checkbox
                    id={`${id}-showPre`}
                    checked={showPrereleases}
                    onCheckedChange={(checked) => {
                      const next = checked === true
                      setShowPrereleases(next)
                      if (
                        !next &&
                        !customVersionSelected &&
                        isPrereleaseTagName(version)
                      ) {
                        setVersionDraft(undefined)
                      }
                    }}
                    disabled={mutation.isPending}
                  />
                  <FieldLabel
                    className="text-ui font-normal text-muted-foreground"
                    htmlFor={`${id}-showPre`}
                  >
                    {t("agentUpgrade.showPrereleases", {
                      count: partitioned.availablePrereleaseCount,
                    })}
                  </FieldLabel>
                </Field>
              )}
              {releasesError && (
                <FieldDescription className="text-ui text-warning">
                  {t("agentUpgrade.releasesLoadFailed")}
                </FieldDescription>
              )}
            </Field>

            {selectVersionValue === CUSTOM_VERSION_VALUE && (
              <Field data-disabled={mutation.isPending}>
                <FieldLabel className="text-ui" htmlFor={`${id}-customVer`}>
                  {t("agentUpgrade.customVersion")}
                </FieldLabel>
                <Input
                  id={`${id}-customVer`}
                  value={version}
                  disabled={mutation.isPending}
                  placeholder="latest"
                  onChange={(event) => setVersionDraft(event.target.value)}
                />
              </Field>
            )}

            <Field data-disabled={mutation.isPending}>
              <FieldLabel className="text-ui" htmlFor={`${id}-proxyPreset`}>
                {t("agentUpgrade.githubProxyPreset")}
              </FieldLabel>
              <Select
                value={matchedProxyPreset}
                onValueChange={(value) => {
                  if (value === GITHUB_PROXY_DIRECT) {
                    setUseGithubProxy(false)
                    setCustomProxySelected(false)
                    setGithubProxyDraft("")
                  } else if (value === GITHUB_PROXY_CUSTOM) {
                    setUseGithubProxy(true)
                    setCustomProxySelected(true)
                  } else if (value) {
                    setUseGithubProxy(true)
                    setCustomProxySelected(false)
                    setGithubProxyDraft(value)
                  }
                }}
                disabled={mutation.isPending}
                items={proxyPresetItems}
              >
                <SelectTrigger id={`${id}-proxyPreset`} className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {proxyPresetItems.map((item) => (
                      <SelectItem key={item.value} value={item.value}>
                        {item.label}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>

            {useGithubProxy && customProxySelected && (
              <Field
                data-invalid={!!errors.githubProxy}
                data-disabled={mutation.isPending}
              >
                <FieldLabel className="text-ui" htmlFor={`${id}-customProxy`}>
                  {t("agentUpgrade.githubProxy")}
                </FieldLabel>
                <Input
                  id={`${id}-customProxy`}
                  value={githubProxy}
                  disabled={mutation.isPending}
                  placeholder="https://githubdown.moyefu.cn/"
                  onChange={(event) => setGithubProxyDraft(event.target.value)}
                />
                {errors.githubProxy && (
                  <FieldError className="text-ui">
                    {errors.githubProxy}
                  </FieldError>
                )}
              </Field>
            )}
          </>
        ) : (
          <Field
            data-invalid={!!errors.downloadUrl}
            data-disabled={mutation.isPending}
          >
            <FieldLabel className="text-ui" htmlFor={`${id}-url`}>
              {t("agentUpgrade.downloadUrl")}
            </FieldLabel>
            <Input
              id={`${id}-url`}
              value={downloadUrl}
              disabled={mutation.isPending}
              placeholder="https://example.com/frp-panel"
              onChange={(event) => setDownloadUrl(event.target.value)}
            />
            {errors.downloadUrl && (
              <FieldError className="text-ui">{errors.downloadUrl}</FieldError>
            )}
          </Field>
        )}

        <Field
          data-invalid={!!errors.httpProxy}
          data-disabled={mutation.isPending}
        >
          <FieldLabel className="text-ui" htmlFor={`${id}-httpProxy`}>
            {t("agentUpgrade.httpProxy")}
          </FieldLabel>
          <Input
            id={`${id}-httpProxy`}
            value={httpProxy}
            disabled={mutation.isPending}
            placeholder="http://127.0.0.1:7890"
            onChange={(event) => setHttpProxy(event.target.value)}
          />
          {errors.httpProxy && (
            <FieldError className="text-ui">{errors.httpProxy}</FieldError>
          )}
        </Field>

        <Field data-disabled={mutation.isPending || !restartService}>
          <FieldLabel className="text-ui" htmlFor={`${id}-svc`}>
            {t("agentUpgrade.serviceName")}
          </FieldLabel>
          <Input
            id={`${id}-svc`}
            value={serviceName}
            disabled={mutation.isPending || !restartService}
            placeholder="frpp-master-v02"
            onChange={(event) => setServiceName(event.target.value)}
          />
        </Field>

        <div className="flex flex-col gap-2">
          <Field orientation="horizontal" data-disabled={mutation.isPending}>
            <Checkbox
              id={`${id}-backup`}
              checked={backup}
              onCheckedChange={(checked) => setBackup(checked === true)}
              disabled={mutation.isPending}
            />
            <FieldLabel className="text-ui" htmlFor={`${id}-backup`}>
              {t("agentUpgrade.backup")}
            </FieldLabel>
          </Field>
          <Field
            orientation="horizontal"
            data-disabled={mutation.isPending || !canRestartLinux}
          >
            <Checkbox
              id={`${id}-restart`}
              checked={restartService}
              onCheckedChange={(checked) => setRestartService(checked === true)}
              disabled={mutation.isPending || !canRestartLinux}
            />
            <FieldLabel className="text-ui" htmlFor={`${id}-restart`}>
              {t("agentUpgrade.restartService")}
            </FieldLabel>
          </Field>
          {!canRestartLinux && (
            <FieldDescription className="text-ui">
              {t("masterUpgrade.noServiceManagerHint")}
            </FieldDescription>
          )}
        </div>

        {!!mutation.error && <RequestError error={mutation.error} />}
      </form>
      <DialogFooter>
        <Button
          type="button"
          variant="outline"
          disabled={mutation.isPending}
          onClick={onCancel}
        >
          {t("common.actions.cancel")}
        </Button>
        <Button type="submit" form={id} disabled={mutation.isPending}>
          {mutation.isPending && <Spinner data-icon="inline-start" />}
          {t("masterUpgrade.confirm")}
        </Button>
      </DialogFooter>
    </DialogContent>
  )
}
