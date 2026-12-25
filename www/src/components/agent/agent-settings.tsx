import { useState } from "react"
import type { FormEvent } from "react"
import { useTranslation } from "react-i18next"
import type { AgentInfo } from "@/lib/pb/types_agent"
import { AgentDesiredState } from "@/lib/pb/types_agent"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Field,
  FieldGroup,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field"
import { DangerZone } from "@/components/base/danger-zone"
import { ConfigurationLayout } from "@/components/base/configuration-layout"
import { RequestError } from "@/components/base/request-error"
import { useMountedRef } from "@/hooks/use-mounted-ref"
import { notifyFailure, notifySuccess } from "@/lib/notify"
import { AgentDeleteDialog } from "./agent-delete"
import { AgentStopDialog } from "./agent-stop-dialog"

type AgentMutationAction = "start" | "stop" | "delete"
export function AgentSettings({
  agent,
  pending,
  canMutate,
  blockedReason,
  onMutation,
  onRename,
}: {
  agent: AgentInfo
  pending: boolean
  canMutate: boolean
  blockedReason?: string // canMutate 为 false 的原因，显示在危险操作的说明下
  onMutation: (action: AgentMutationAction) => Promise<void>
  onRename: (name: string) => Promise<void>
}) {
  const { t } = useTranslation()
  const mounted = useMountedRef()
  const [nameDraft, setNameDraft] = useState<string>()
  const [nameInvalid, setNameInvalid] = useState(false)
  const [renameError, setRenameError] = useState<unknown>()
  const [stopping, setStopping] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [error, setError] = useState<unknown>()
  const currentName = nameDraft ?? agent.name
  const trimmedName = currentName.trim()
  const canRename =
    !pending &&
    canMutate &&
    !!trimmedName &&
    trimmedName !== agent.name
  async function submitRename(event: FormEvent) {
    event.preventDefault()
    if (pending || !canMutate) return
    if (!trimmedName || Array.from(trimmedName).length > 255) {
      setNameInvalid(true)
      return
    }
    if (trimmedName === agent.name) return
    setNameInvalid(false)
    setRenameError(undefined)
    try {
      await onRename(trimmedName)
      if (mounted.current) setNameDraft(undefined)
      notifySuccess(t("agent.settings.renamed", { name: trimmedName }))
    } catch (failure) {
      if (mounted.current) setRenameError(failure)
      else notifyFailure(failure, t)
    }
  }
  // 启用直接生效，停用先确认；停用的失败留在弹窗里，启用的失败显示在页面上
  async function change(action: "start" | "stop") {
    if (pending || !canMutate) return
    setError(undefined)
    try {
      await onMutation(action)
      // 节点业务由节点同步后才真正启停，启用和停用都提示
      notifySuccess(
        t(action === "start" ? "edit.enabled" : "edit.disabled", {
          name: agent.name,
        }),
        t("agent.settings.syncPending")
      )
      setStopping(false)
    } catch (failure) {
      if (mounted.current) setError(failure)
      else notifyFailure(failure, t)
    }
  }
  return (
    <div className="flex min-w-0 flex-col gap-4">
      <ConfigurationLayout title={t("agent.columns.name")}>
        <form onSubmit={(event) => void submitRename(event)} noValidate>
          <FieldGroup>
            <Field data-invalid={nameInvalid}>
              <FieldLabel className="sr-only text-ui" htmlFor="agent-settings-name">
                {t("agent.columns.name")}
              </FieldLabel>
              <div className="flex flex-wrap items-center gap-2">
                <Input
                  id="agent-settings-name"
                  className="min-w-0 flex-1 sm:max-w-sm"
                  value={currentName}
                  onChange={(event) => {
                    setNameDraft(event.target.value)
                    setNameInvalid(false)
                    setRenameError(undefined)
                  }}
                  disabled={pending || !canMutate}
                  aria-invalid={nameInvalid}
                />
                <Button
                  type="submit"
                  variant="outline"
                  focusableWhenDisabled
                  disabled={!canRename}
                >
                  {t("ingress.apply")}
                </Button>
              </div>
              <FieldDescription className="text-ui">
                {t("agent.settings.nameHint")}
              </FieldDescription>
              {nameInvalid && (
                <FieldError className="text-ui">
                  {t("agent.create.invalidName")}
                </FieldError>
              )}
            </Field>
          </FieldGroup>
        </form>
        {!!renameError && <RequestError error={renameError} />}
      </ConfigurationLayout>
      <ConfigurationLayout title={t("agent.settings.control")}>
        <FieldGroup>
          <Field>
            <FieldDescription className="text-ui">
              {t("agent.settings.controlHint")}
            </FieldDescription>
            <div className="flex flex-wrap gap-2">
              <Button
                variant="outline"
                focusableWhenDisabled
                disabled={
                  pending ||
                  !canMutate ||
                  agent.desiredState === AgentDesiredState.RUNNING
                }
                onClick={() => void change("start")}
              >
                {t("agent.settings.start")}
              </Button>
              <Button
                variant="outline"
                focusableWhenDisabled
                disabled={
                  pending ||
                  !canMutate ||
                  agent.desiredState === AgentDesiredState.STOPPED
                }
                onClick={() => {
                  setError(undefined)
                  setStopping(true)
                }}
              >
                {t("agent.settings.stop")}
              </Button>
            </div>
          </Field>
        </FieldGroup>
        {!!error && !stopping && <RequestError error={error} />}
      </ConfigurationLayout>
      <DangerZone
        description={t("agent.settings.deleteHint")}
        actionLabel={t("agent.settings.delete")}
        disabled={pending || !canMutate}
        disabledReason={blockedReason}
        onAction={() => setDeleting(true)}
      />
      <AgentStopDialog
        agent={agent}
        open={stopping}
        error={error}
        pending={pending}
        blocked={!canMutate}
        onOpenChange={setStopping}
        onConfirm={() => void change("stop")}
      />
      <AgentDeleteDialog
        agent={agent}
        open={deleting}
        pending={pending}
        disabled={!canMutate}
        onDelete={async () => {
          await onMutation("delete")
          setDeleting(false)
        }}
        onOpenChange={setDeleting}
      />
    </div>
  )
}
