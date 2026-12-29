import { useId, useState } from "react"
import type { FormEvent } from "react"
import {
  useIsMutating,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"
import { useTranslation } from "react-i18next"
import {
  installAgentWireGuard,
  isActiveInstallProgress,
} from "@/lib/api/agent"
import { agentUpgradeStatusOptions } from "@/lib/query/agent"
import { notifySuccess } from "@/lib/notify"
import { defaultWindowsWireGuardMsiUrl } from "@/lib/wireguard-windows"
import { ComponentInstallProgressCard } from "@/components/base/component-install-progress"
import { RequestError } from "@/components/base/request-error"
import { Button } from "@/components/ui/button"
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
import { Spinner } from "@/components/ui/spinner"

type WireGuardInstallDialogProps = {
  open: boolean
  agentId?: string
  agentName?: string
  arch?: string
  onOpenChange: (open: boolean) => void
  onInstalled?: () => void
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

export function WireGuardInstallDialog(props: WireGuardInstallDialogProps) {
  const installing =
    useIsMutating({
      mutationKey: ["agents", "installWireGuard", props.agentId],
    }) > 0
  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!installing) props.onOpenChange(open)
      }}
    >
      {props.open && props.agentId && (
        <WireGuardInstallForm {...props} agentId={props.agentId} />
      )}
    </Dialog>
  )
}

function WireGuardInstallForm({
  agentId,
  agentName,
  arch,
  onOpenChange,
  onInstalled,
}: Omit<WireGuardInstallDialogProps, "open" | "agentId"> & {
  agentId: string
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const id = useId()
  const [downloadUrl, setDownloadUrl] = useState("")
  const [httpProxy, setHttpProxy] = useState("")
  const [submitted, setSubmitted] = useState(false)
  const [errors, setErrors] = useState<{ url?: string; proxy?: string }>({})
  const defaultUrl = defaultWindowsWireGuardMsiUrl(arch)

  const mutation = useMutation({
    mutationKey: ["agents", "installWireGuard", agentId],
    mutationFn: () =>
      installAgentWireGuard({
        agent_id: agentId,
        download_url: downloadUrl.trim() || undefined,
        http_proxy: httpProxy.trim() || undefined,
      }),
    onSuccess: (result) => {
      void queryClient.invalidateQueries({
        queryKey: ["agents", "upgradeStatus"],
      })
      void queryClient.invalidateQueries({ queryKey: ["wg"] })
      const name = agentName || agentId
      notifySuccess(
        t(
          result.already_installed
            ? "wireguardInstall.alreadyInstalled"
            : "wireguardInstall.installed",
          { name }
        )
      )
      onInstalled?.()
      onOpenChange(false)
    },
  })

  const upgradeStatus = useQuery(
    agentUpgradeStatusOptions([agentId], true, mutation.isPending)
  )
  const installProgress = upgradeStatus.data?.installs?.[agentId]?.wireguard

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    event.stopPropagation()
    if (mutation.isPending) return
    const nextErrors: { url?: string; proxy?: string } = {}
    const trimmedUrl = downloadUrl.trim()
    const trimmedProxy = httpProxy.trim()
    if (trimmedUrl && !isValidHttpUrl(trimmedUrl)) {
      nextErrors.url = t("wireguardInstall.invalidUrl")
    }
    if (trimmedProxy && !isValidHttpUrl(trimmedProxy)) {
      nextErrors.proxy = t("wireguardInstall.invalidProxy")
    }
    setErrors(nextErrors)
    if (Object.keys(nextErrors).length > 0) return
    setSubmitted(true)
    mutation.mutate()
    setTimeout(() => {
      void upgradeStatus.refetch()
    }, 300)
  }

  return (
    <DialogContent
      className="text-body sm:max-w-lg"
      showCloseButton={!mutation.isPending}
    >
      <DialogHeader>
        <DialogTitle className="text-section">
          {t("wireguardInstall.title", { name: agentName || agentId })}
        </DialogTitle>
        <DialogDescription className="text-ui">
          {t("wireguardInstall.description")}
        </DialogDescription>
      </DialogHeader>
      <form
        id={id}
        onSubmit={handleSubmit}
        className="flex min-w-0 flex-col gap-4"
        noValidate
      >
        <div className="rounded border border-border/70 bg-muted/30 px-3 py-2 text-xs">
          <div className="font-medium text-muted-foreground">
            {t("wireguardInstall.defaultSource")}
          </div>
          <div className="mt-1 break-all font-mono">{defaultUrl}</div>
        </div>
        <Field data-invalid={!!errors.url} data-disabled={mutation.isPending}>
          <FieldLabel className="text-ui" htmlFor={`${id}-url`}>
            {t("wireguardInstall.customUrl")}
          </FieldLabel>
          <Input
            id={`${id}-url`}
            value={downloadUrl}
            disabled={mutation.isPending}
            aria-invalid={!!errors.url}
            placeholder={t("wireguardInstall.customUrlPlaceholder")}
            onChange={(event) => {
              setDownloadUrl(event.target.value)
              setErrors((prev) => ({ ...prev, url: undefined }))
            }}
          />
          <FieldDescription className="text-ui">
            {t("wireguardInstall.customUrlHint")}
          </FieldDescription>
          {errors.url && (
            <FieldError className="text-ui">{errors.url}</FieldError>
          )}
        </Field>
        <Field
          data-invalid={!!errors.proxy}
          data-disabled={mutation.isPending}
        >
          <FieldLabel className="text-ui" htmlFor={`${id}-proxy`}>
            {t("wireguardInstall.httpProxy")}
          </FieldLabel>
          <Input
            id={`${id}-proxy`}
            value={httpProxy}
            disabled={mutation.isPending}
            aria-invalid={!!errors.proxy}
            placeholder={t("wireguardInstall.httpProxyPlaceholder")}
            onChange={(event) => {
              setHttpProxy(event.target.value)
              setErrors((prev) => ({ ...prev, proxy: undefined }))
            }}
          />
          <FieldDescription className="text-ui">
            {t("wireguardInstall.httpProxyHint")}
          </FieldDescription>
          {errors.proxy && (
            <FieldError className="text-ui">{errors.proxy}</FieldError>
          )}
        </Field>
        <ComponentInstallProgressCard
          pending={mutation.isPending}
          progress={
            mutation.isPending ||
            submitted ||
            isActiveInstallProgress(installProgress)
              ? installProgress
              : undefined
          }
        />
        {!!mutation.error && <RequestError error={mutation.error} />}
      </form>
      <DialogFooter>
        <Button
          type="button"
          variant="outline"
          disabled={mutation.isPending}
          onClick={() => onOpenChange(false)}
        >
          {t("common.actions.cancel")}
        </Button>
        <Button type="submit" form={id} disabled={mutation.isPending}>
          {mutation.isPending && <Spinner data-icon="inline-start" />}
          {t(
            mutation.isPending
              ? "wireguardInstall.installing"
              : "wireguardInstall.submit"
          )}
        </Button>
      </DialogFooter>
    </DialogContent>
  )
}
