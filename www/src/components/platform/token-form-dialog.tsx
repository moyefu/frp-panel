import { useState } from "react"
import { useMutation } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"
import { AlertTriangleIcon } from "lucide-react"
import { CodeBlock } from "@/components/base/code-block"
import { RequestError } from "@/components/base/request-error"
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
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Spinner } from "@/components/ui/spinner"
import { Textarea } from "@/components/ui/textarea"
import {
  createToken,
  updateToken,
  type TokenInfo,
  type TokenPermissionModule,
  type TokenType,
} from "@/lib/api/token"
import { notifySuccess } from "@/lib/notify"
import {
  buildAPISnippet,
  buildJoinSnippet,
  buildMCPConfigSnippet,
  getModuleDescriptionKey,
  getModuleLabelKey,
  tokenTypeLabels,
} from "./token-i18n"

type ExpiryPreset = "never" | "7d" | "30d" | "90d" | "365d" | "custom"

function toLocalDateTimeInput(ms: number): string {
  const date = new Date(ms)
  const pad = (n: number) => String(n).padStart(2, "0")
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function resolveExpiryMs(
  preset: ExpiryPreset,
  customValue: string
): { expiresAtMs?: number; clearExpiresAt?: boolean; error?: string } {
  const now = Date.now()
  switch (preset) {
    case "never":
      return { clearExpiresAt: true }
    case "7d":
      return { expiresAtMs: now + 7 * 86400_000 }
    case "30d":
      return { expiresAtMs: now + 30 * 86400_000 }
    case "90d":
      return { expiresAtMs: now + 90 * 86400_000 }
    case "365d":
      return { expiresAtMs: now + 365 * 86400_000 }
    case "custom": {
      if (!customValue.trim()) return { error: "empty" }
      const parsed = new Date(customValue).getTime()
      if (!Number.isFinite(parsed) || parsed <= now) return { error: "past" }
      return { expiresAtMs: parsed }
    }
  }
}

export function TokenFormDialog({
  open,
  type,
  editing,
  modules,
  onOpenChange,
  onSaved,
}: {
  open: boolean
  type: TokenType
  editing?: TokenInfo
  modules: TokenPermissionModule[]
  onOpenChange(open: boolean): void
  onSaved(): void
}) {
  const { t } = useTranslation()
  const isEdit = Boolean(editing)
  const effectiveType: TokenType = editing?.type ?? type
  const supportsScopes = effectiveType !== "join"

  const [name, setName] = useState("")
  const [remark, setRemark] = useState("")
  const [expiryPreset, setExpiryPreset] = useState<ExpiryPreset>("never")
  const [customExpiry, setCustomExpiry] = useState("")
  const [scopes, setScopes] = useState<Set<string>>(() => new Set())
  const [validationError, setValidationError] = useState<{
    name?: string
    scopes?: string
    expiry?: string
  }>({})
  const [createdToken, setCreatedToken] = useState<string>()

  // Reset local draft whenever the dialog opens for a new target.
  const [lastKey, setLastKey] = useState("")
  const openKey = open ? `${effectiveType}:${editing?.id ?? "new"}` : ""
  if (openKey !== lastKey) {
    setLastKey(openKey)
    if (open) {
      setName(editing?.name ?? "")
      setRemark(editing?.remark ?? "")
      setExpiryPreset(editing?.expires_at_ms ? "custom" : "never")
      setCustomExpiry(
        editing?.expires_at_ms
          ? toLocalDateTimeInput(editing.expires_at_ms)
          : ""
      )
      setScopes(new Set(editing?.scopes ?? []))
      setValidationError({})
      setCreatedToken(undefined)
    }
  }

  const save = useMutation({
    mutationFn: async () => {
      if (isEdit && editing) {
        const expiry = resolveExpiryMs(expiryPreset, customExpiry)
        return updateToken({
          id: editing.id,
          name: name.trim(),
          remark: remark.trim(),
          scopes: [...scopes],
          expires_at_ms: expiry.expiresAtMs,
          clear_expires_at: expiry.clearExpiresAt,
        })
      }
      const expiry = resolveExpiryMs(expiryPreset, customExpiry)
      return createToken({
        type: effectiveType,
        name: name.trim(),
        remark: remark.trim(),
        scopes: supportsScopes ? [...scopes] : undefined,
        expires_at_ms: expiry.expiresAtMs,
      })
    },
    onSuccess: (result) => {
      onSaved()
      if ("token" in result && typeof result.token === "string") {
        setCreatedToken(result.token)
        notifySuccess(t("tokens.created"))
      } else {
        notifySuccess(t("tokens.updated"))
        onOpenChange(false)
      }
    },
  })

  function handleSubmit() {
    const errors: { name?: string; scopes?: string; expiry?: string } = {}
    if (!name.trim()) errors.name = t("tokens.validation.nameRequired")
    if (supportsScopes && scopes.size === 0)
      errors.scopes = t("tokens.validation.scopesRequired")
    const expiry = resolveExpiryMs(expiryPreset, customExpiry)
    if (expiry.error === "empty")
      errors.expiry = t("tokens.validation.expiryRequired")
    else if (expiry.error === "past")
      errors.expiry = t("tokens.validation.expiryPast")
    setValidationError(errors)
    if (errors.name || errors.scopes || errors.expiry) return
    save.reset()
    save.mutate()
  }

  function toggleScope(scope: string, checked: boolean) {
    setScopes((prev) => {
      const next = new Set(prev)
      if (checked) next.add(scope)
      else next.delete(scope)
      return next
    })
    setValidationError((prev) => ({ ...prev, scopes: undefined }))
  }

  function applyPreset(kind: "all" | "readonly" | "standard_rw" | "clear") {
    const next = new Set<string>()
    if (kind !== "clear") {
      for (const mod of modules) {
        if (mod.read_scope) next.add(mod.read_scope)
        if (
          kind === "all" && mod.write_scope
        ) {
          next.add(mod.write_scope)
        } else if (
          kind === "standard_rw" &&
          mod.write_scope &&
          !mod.dangerous &&
          !mod.admin_only
        ) {
          next.add(mod.write_scope)
        }
      }
    }
    setScopes(next)
    setValidationError((prev) => ({ ...prev, scopes: undefined }))
  }

  const expiryOptions: { value: ExpiryPreset; label: string }[] = [
    { value: "never", label: t("tokens.neverExpires") },
    { value: "7d", label: t("tokens.expiryPresets.d7") },
    { value: "30d", label: t("tokens.expiryPresets.d30") },
    { value: "90d", label: t("tokens.expiryPresets.d90") },
    { value: "365d", label: t("tokens.expiryPresets.y1") },
    { value: "custom", label: t("tokens.expiryPresets.custom") },
  ]

  const typeLabel = t(tokenTypeLabels[effectiveType])

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!save.isPending) onOpenChange(next)
      }}
    >
      <DialogContent className="max-w-[calc(100vw-2rem)] text-body sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle className="text-section">
            {createdToken
              ? t("tokens.createdTitle", { type: typeLabel })
              : isEdit
                ? t("tokens.editTitle", { name: editing?.name ?? "" })
                : t("tokens.createTitle", { type: typeLabel })}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {createdToken
              ? t("tokens.createdOnceHint")
              : supportsScopes
                ? t("tokens.formHint")
                : t("tokens.joinFormHint")}
          </DialogDescription>
        </DialogHeader>

        {createdToken ? (
          <div className="flex max-h-[65vh] min-w-0 flex-col gap-4 overflow-auto">
            <CodeBlock
              label={t("tokens.plaintextLabel")}
              value={createdToken}
              copyLabel={t("common.actions.copy")}
            />
            {effectiveType === "mcp" && (
              <CodeBlock
                label={t("tokens.mcpConfigLabel")}
                value={buildMCPConfigSnippet(createdToken)}
                copyLabel={t("common.actions.copy")}
              />
            )}
            {effectiveType === "api" && (
              <CodeBlock
                label={t("tokens.apiExampleLabel")}
                value={buildAPISnippet(createdToken)}
                copyLabel={t("common.actions.copy")}
              />
            )}
            {effectiveType === "join" && (
              <CodeBlock
                label={t("tokens.joinExampleLabel")}
                value={buildJoinSnippet(createdToken)}
                copyLabel={t("common.actions.copy")}
              />
            )}
            <DialogFooter>
              <Button onClick={() => onOpenChange(false)}>
                {t("tokens.done")}
              </Button>
            </DialogFooter>
          </div>
        ) : (
          <div className="flex max-h-[65vh] min-w-0 flex-col gap-4 overflow-auto pr-1">
            {save.isError && <RequestError error={save.error} />}

            <Field>
              <FieldLabel htmlFor="token-name">{t("tokens.name")}</FieldLabel>
              <Input
                id="token-name"
                value={name}
                maxLength={128}
                placeholder={t("tokens.namePlaceholder")}
                onChange={(event) => {
                  setName(event.target.value)
                  setValidationError((prev) => ({ ...prev, name: undefined }))
                }}
              />
              {validationError.name && (
                <FieldError>{validationError.name}</FieldError>
              )}
            </Field>

            <Field>
              <FieldLabel htmlFor="token-remark">
                {t("tokens.remark")}
              </FieldLabel>
              <Textarea
                id="token-remark"
                rows={2}
                maxLength={500}
                value={remark}
                placeholder={t("tokens.remarkPlaceholder")}
                onChange={(event) => setRemark(event.target.value)}
              />
            </Field>

            <Field>
              <FieldLabel htmlFor="token-expiry">
                {t("tokens.expiresAt")}
              </FieldLabel>
              <div className="flex flex-col gap-2 sm:flex-row">
                <Select
                  value={expiryPreset}
                  onValueChange={(value) => {
                    if (value) setExpiryPreset(value as ExpiryPreset)
                    setValidationError((prev) => ({
                      ...prev,
                      expiry: undefined,
                    }))
                  }}
                >
                  <SelectTrigger id="token-expiry" className="sm:w-48">
                    <SelectValue>
                      {expiryOptions.find((o) => o.value === expiryPreset)
                        ?.label ?? ""}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent>
                    {expiryOptions.map((option) => (
                      <SelectItem key={option.value} value={option.value}>
                        {option.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {expiryPreset === "custom" && (
                  <Input
                    type="datetime-local"
                    aria-label={t("tokens.expiryPresets.custom")}
                    className="sm:flex-1"
                    value={customExpiry}
                    onChange={(event) => {
                      setCustomExpiry(event.target.value)
                      setValidationError((prev) => ({
                        ...prev,
                        expiry: undefined,
                      }))
                    }}
                  />
                )}
              </div>
              {validationError.expiry && (
                <FieldError>{validationError.expiry}</FieldError>
              )}
            </Field>

            {supportsScopes && (
              <Field>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <FieldLabel>{t("tokens.permissions")}</FieldLabel>
                  <div className="flex flex-wrap gap-2">
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => applyPreset("all")}
                    >
                      {t("tokens.presets.all")}
                    </Button>
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => applyPreset("readonly")}
                    >
                      {t("tokens.presets.readonly")}
                    </Button>
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => applyPreset("standard_rw")}
                    >
                      {t("tokens.presets.standardRw")}
                    </Button>
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => applyPreset("clear")}
                    >
                      {t("tokens.presets.clear")}
                    </Button>
                  </div>
                </div>
                <FieldDescription className="text-ui">
                  {t("tokens.scopeMatrixHint")}
                </FieldDescription>
                <div className="overflow-x-auto rounded-md border">
                  <table className="w-full text-left text-table">
                    <thead className="border-b bg-muted/40 text-ui color-muted">
                      <tr>
                        <th className="px-3 py-2 font-medium">
                          {t("tokens.moduleColumn")}
                        </th>
                        <th className="w-20 px-3 py-2 text-center font-medium">
                          {t("tokens.readColumn")}
                        </th>
                        <th className="w-20 px-3 py-2 text-center font-medium">
                          {t("tokens.writeColumn")}
                        </th>
                      </tr>
                    </thead>
                    <tbody className="divide-y">
                      {modules.map((mod) => {
                        const labelKey = getModuleLabelKey(mod.id)
                        const descKey = getModuleDescriptionKey(mod.id)
                        return (
                          <tr key={mod.id}>
                            <td className="px-3 py-2">
                              <div className="flex flex-wrap items-center gap-2">
                                <span>{labelKey ? t(labelKey) : mod.id}</span>
                                {mod.dangerous && (
                                  <Badge
                                    variant="destructive"
                                    className="gap-1"
                                  >
                                    <AlertTriangleIcon className="size-3" />
                                    {t("tokens.dangerousBadge")}
                                  </Badge>
                                )}
                                {mod.admin_only && (
                                  <Badge variant="outline">
                                    {t("tokens.adminOnlyBadge")}
                                  </Badge>
                                )}
                              </div>
                              {descKey && (
                                <p className="text-ui color-muted">
                                  {t(descKey)}
                                </p>
                              )}
                            </td>
                            <td className="px-3 py-2 text-center">
                              {mod.read_scope ? (
                                <Checkbox
                                  checked={scopes.has(mod.read_scope)}
                                  aria-label={`${labelKey ? t(labelKey) : mod.id} ${t("tokens.readColumn")}`}
                                  onCheckedChange={(checked) =>
                                    toggleScope(
                                      mod.read_scope!,
                                      Boolean(checked)
                                    )
                                  }
                                />
                              ) : (
                                <span className="color-muted">—</span>
                              )}
                            </td>
                            <td className="px-3 py-2 text-center">
                              {mod.write_scope ? (
                                <Checkbox
                                  checked={scopes.has(mod.write_scope)}
                                  aria-label={`${labelKey ? t(labelKey) : mod.id} ${t("tokens.writeColumn")}`}
                                  onCheckedChange={(checked) =>
                                    toggleScope(
                                      mod.write_scope!,
                                      Boolean(checked)
                                    )
                                  }
                                />
                              ) : (
                                <span className="color-muted">—</span>
                              )}
                            </td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
                {validationError.scopes && (
                  <FieldError>{validationError.scopes}</FieldError>
                )}
              </Field>
            )}

            <DialogFooter className="flex-row justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                disabled={save.isPending}
                onClick={() => onOpenChange(false)}
              >
                {t("common.actions.cancel")}
              </Button>
              <Button
                type="button"
                disabled={save.isPending}
                onClick={handleSubmit}
              >
                {save.isPending && (
                  <Spinner
                    data-icon="inline-start"
                    aria-label={t("common.loading")}
                  />
                )}
                {isEdit ? t("tokens.save") : t("tokens.create")}
              </Button>
            </DialogFooter>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
