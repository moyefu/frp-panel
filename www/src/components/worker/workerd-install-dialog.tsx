import { useId, useState } from "react"
import type { FormEvent } from "react"
import { useStore } from "@nanostores/react"
import { useTranslation } from "react-i18next"
import { useQuery } from "@tanstack/react-query"
import { isActiveInstallProgress } from "@/lib/api/agent"
import {
  GITHUB_PROXY_CUSTOM,
  GITHUB_PROXY_PRESETS,
  matchGithubProxyPreset,
} from "@/lib/agent-install"
import {
  $connectionPreferences,
  resolveConnectionPreferences,
} from "@/lib/connection-preferences"
import { agentStatusOptions, agentUpgradeStatusOptions } from "@/lib/query/agent"
import { platformOptions } from "@/lib/query/platform"
import {
  DEFAULT_WORKERD_LINUX_AMD64_URL,
  defaultWorkerdUrlForPlatform,
  detectWorkerdArch,
  detectWorkerdOS,
  resolveWorkerdInstallUrl,
} from "@/lib/workerd-install"
import { ComponentInstallProgressCard } from "@/components/base/component-install-progress"
import { RequestError } from "@/components/base/request-error"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Spinner } from "@/components/ui/spinner"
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
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"

type WorkerdInstallDialogProps = {
  open: boolean
  agentId?: string
  agentName?: string
  agentOnline?: boolean
  agentSessionId?: string
  workerName?: string
  pending: boolean
  error: unknown
  onOpenChange: (open: boolean) => void
  onSubmit: (downloadUrl: string) => void
}

export function WorkerdInstallDialog(props: WorkerdInstallDialogProps) {
  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!props.pending) props.onOpenChange(open)
      }}
    >
      {props.open && props.agentId && (
        <WorkerdInstallForm {...props} agentId={props.agentId} />
      )}
    </Dialog>
  )
}

function isValidHttpUrl(value: string): boolean {
  try {
    const parsed = new URL(value)
    return parsed.protocol === "http:" || parsed.protocol === "https:"
  } catch {
    return false
  }
}

function WorkerdInstallForm({
  agentId,
  agentName,
  agentOnline,
  agentSessionId,
  workerName,
  pending,
  error,
  onSubmit,
}: WorkerdInstallDialogProps & { agentId: string }) {
  const { t } = useTranslation()
  const id = useId()
  const preferences = useStore($connectionPreferences)
  const platform = useQuery(platformOptions)
  const proxyDefault = preferences.useServerGithubProxy
    ? resolveConnectionPreferences(platform.data).githubProxyUrl
    : preferences.githubProxyUrl

  const upgradeStatus = useQuery(
    agentUpgradeStatusOptions([agentId], true, pending)
  )
  const statusProbe = useQuery({
    ...agentStatusOptions(agentId, agentSessionId ?? ""),
    enabled: !!agentOnline && !!agentSessionId,
  })
  const runtimeEnv = upgradeStatus.data?.runtimeEnvs?.[agentId]
  const installProgress = upgradeStatus.data?.installs?.[agentId]?.workerd
  const os = detectWorkerdOS(
    runtimeEnv?.os,
    statusProbe.data?.version?.platform
  )
  const arch = detectWorkerdArch(
    runtimeEnv?.arch,
    statusProbe.data?.version?.platform
  )

  const [useGithubProxy, setUseGithubProxy] = useState(true)
  const [githubProxyDraft, setGithubProxyDraft] = useState<string>()
  const githubProxy = githubProxyDraft ?? proxyDefault
  const [customProxySelected, setCustomProxySelected] = useState(
    () => matchGithubProxyPreset(proxyDefault) === GITHUB_PROXY_CUSTOM
  )
  const [downloadUrl, setDownloadUrl] = useState("")
  const [submitted, setSubmitted] = useState(false)
  const [invalid, setInvalid] = useState<Record<string, string>>({})

  const presetItems = [
    ...GITHUB_PROXY_PRESETS.map((preset) => ({
      value: preset.url,
      label: preset.label,
    })),
    {
      value: GITHUB_PROXY_CUSTOM,
      label: t("agentAccess.githubProxyCustom"),
    },
  ]
  const matchedPreset = customProxySelected
    ? GITHUB_PROXY_CUSTOM
    : matchGithubProxyPreset(githubProxy)

  const defaultPlatformUrl = defaultWorkerdUrlForPlatform(os, arch)
  const unsupportedPlatform = !!os && !!arch && !defaultPlatformUrl
  const resolvedUrl = resolveWorkerdInstallUrl({
    customUrl: downloadUrl,
    useGithubProxy,
    githubProxy,
    os,
    arch,
  })
  const placeholderUrl = defaultPlatformUrl ?? DEFAULT_WORKERD_LINUX_AMD64_URL

  function handleSubmit(event: FormEvent) {
    event.preventDefault()
    event.stopPropagation()
    if (pending) return
    const issues: Record<string, string> = {}
    const trimmedUrl = downloadUrl.trim()
    if (trimmedUrl && !isValidHttpUrl(trimmedUrl)) {
      issues.downloadUrl = t("worker.installInvalidUrl")
    }
    const trimmedProxy = githubProxy.trim()
    if (useGithubProxy && trimmedProxy && !isValidHttpUrl(trimmedProxy)) {
      issues.githubProxy = t("worker.installInvalidUrl")
    }
    setInvalid(issues)
    if (Object.keys(issues).length) return
    setSubmitted(true)
    onSubmit(resolvedUrl)
    setTimeout(() => {
      void upgradeStatus.refetch()
    }, 300)
  }

  return (
    <DialogContent className="text-body" showCloseButton={!pending}>
      <DialogHeader>
        <DialogTitle className="text-section">
          {workerName
            ? t("worker.installTitle", {
                name: workerName,
                node: agentName || agentId,
              })
            : t("worker.installNodeTitle", {
                node: agentName || agentId,
              })}
        </DialogTitle>
        <DialogDescription className="text-ui">
          {t("worker.installHelp")}
        </DialogDescription>
      </DialogHeader>
      <form
        id={id}
        onSubmit={handleSubmit}
        className="flex flex-col gap-4"
        noValidate
      >
        <Field orientation="horizontal" data-disabled={pending}>
          <Checkbox
            id={`${id}-useProxy`}
            checked={useGithubProxy}
            onCheckedChange={setUseGithubProxy}
            disabled={pending}
          />
          <FieldLabel className="text-ui" htmlFor={`${id}-useProxy`}>
            {t("worker.installUseGithubProxy")}
          </FieldLabel>
        </Field>
        {useGithubProxy && (
          <>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor={`${id}-proxyPreset`}>
                {t("worker.installGithubProxy")}
              </FieldLabel>
              <Select
                value={matchedPreset}
                onValueChange={(value) => {
                  if (value === GITHUB_PROXY_CUSTOM) {
                    setCustomProxySelected(true)
                  } else if (value) {
                    setCustomProxySelected(false)
                    setGithubProxyDraft(value)
                  }
                }}
                disabled={pending}
                items={presetItems}
              >
                <SelectTrigger id={`${id}-proxyPreset`} className="w-full">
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
            {customProxySelected && (
              <Field
                data-invalid={!!invalid.githubProxy}
                data-disabled={pending}
              >
                <FieldLabel className="text-ui" htmlFor={`${id}-customProxy`}>
                  {t("worker.installCustomGithubProxy")}
                </FieldLabel>
                <Input
                  id={`${id}-customProxy`}
                  type="url"
                  disabled={pending}
                  value={githubProxy}
                  aria-invalid={!!invalid.githubProxy}
                  placeholder="https://githubdown.moyefu.cn/"
                  onChange={(event) => setGithubProxyDraft(event.target.value)}
                />
                {invalid.githubProxy && (
                  <FieldError className="text-ui">
                    {invalid.githubProxy}
                  </FieldError>
                )}
              </Field>
            )}
          </>
        )}
        <Field data-invalid={!!invalid.downloadUrl} data-disabled={pending}>
          <FieldLabel className="text-ui" htmlFor={`${id}-url`}>
            {t("worker.installUrl")}
          </FieldLabel>
          <Input
            id={`${id}-url`}
            type="url"
            disabled={pending}
            value={downloadUrl}
            aria-invalid={!!invalid.downloadUrl}
            placeholder={placeholderUrl}
            onChange={(event) => setDownloadUrl(event.target.value)}
          />
          <FieldDescription className="text-ui">
            {t("worker.installUrlHint")}
          </FieldDescription>
          {invalid.downloadUrl && (
            <FieldError className="text-ui">{invalid.downloadUrl}</FieldError>
          )}
        </Field>
        <div className="rounded border border-border/60 bg-muted/30 px-3 py-2 text-xs">
          <div className="text-muted-foreground">
            {t("worker.installResolvedUrl")}
          </div>
          <div className="mt-0.5 font-mono break-all">
            {resolvedUrl || t("worker.installDefaultFallback")}
          </div>
        </div>
        {unsupportedPlatform && !downloadUrl.trim() && (
          <p
            role="status"
            className="rounded border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-700 dark:text-amber-300"
          >
            {t("worker.installUnsupportedPlatform")}
          </p>
        )}
        <ComponentInstallProgressCard
          pending={pending}
          progress={
            pending || submitted || isActiveInstallProgress(installProgress)
              ? installProgress
              : undefined
          }
        />
        {!!error && <RequestError error={error} />}
      </form>
      <DialogFooter>
        <Button type="submit" form={id} disabled={pending}>
          {pending && <Spinner data-icon="inline-start" />}
          {t(pending ? "componentInstall.installingButton" : "worker.install")}
        </Button>
      </DialogFooter>
    </DialogContent>
  )
}
