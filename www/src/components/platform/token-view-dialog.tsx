import { useTranslation } from "react-i18next"
import { formatTimestamp, type Locale } from "@/i18n"
import {
  InformationField,
  InformationFields,
} from "@/components/base/basic-information"
import { CodeBlock } from "@/components/base/code-block"
import { StatusBadge } from "@/components/base/status-badge"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import type { TokenInfo } from "@/lib/api/token"
import {
  buildAPISnippet,
  buildJoinSnippet,
  buildMCPConfigSnippet,
  getModuleLabelKey,
  tokenTypeLabels,
} from "./token-i18n"

function formatScopeLabel(
  scope: string,
  lookupModule: (id: string) => string,
  readLabel: string,
  writeLabel: string
): string {
  const [moduleId, action] = scope.split(":")
  const moduleName = lookupModule(moduleId)
  const actionLabel =
    action === "read" ? readLabel : action === "write" ? writeLabel : action
  return `${moduleName} · ${actionLabel}`
}

export function TokenViewDialog({
  token,
  nowMs,
  onOpenChange,
}: {
  token?: TokenInfo
  nowMs: number
  onOpenChange(open: boolean): void
}) {
  const { t, i18n } = useTranslation()
  const language = i18n.language as Locale

  const isRevoked = token?.revoked_at_ms !== undefined
  const isExpired =
    token?.expires_at_ms !== undefined && token.expires_at_ms <= nowMs

  return (
    <Dialog open={Boolean(token)} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[calc(100vw-2rem)] text-body sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle className="text-section">
            {token?.name ?? ""}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {t("tokens.viewHint")}
          </DialogDescription>
        </DialogHeader>

        {token && (
          <div className="flex max-h-[65vh] min-w-0 flex-col gap-4 overflow-auto">
            <InformationFields>
              <InformationField label={t("tokens.type")}>
                {t(tokenTypeLabels[token.type])}
              </InformationField>
              <InformationField label={t("tokens.status")}>
                {isRevoked ? (
                  <StatusBadge tone="destructive">
                    {t("tokens.revoked")}
                  </StatusBadge>
                ) : isExpired ? (
                  <StatusBadge tone="neutral">{t("tokens.expired")}</StatusBadge>
                ) : (
                  <StatusBadge tone="success">{t("tokens.valid")}</StatusBadge>
                )}
              </InformationField>
              <InformationField label={t("tokens.prefix")}>
                <span className="font-mono">
                  {token.token_prefix || t("tokens.legacyPrefix")}
                </span>
              </InformationField>
              <InformationField label={t("tokens.expiresAt")}>
                {token.expires_at_ms === undefined
                  ? t("tokens.neverExpires")
                  : formatTimestamp(BigInt(token.expires_at_ms), language)}
              </InformationField>
              <InformationField label={t("tokens.createdAt")}>
                {formatTimestamp(BigInt(token.created_at_ms), language)}
              </InformationField>
              <InformationField label={t("tokens.updatedAt")}>
                {token.updated_at_ms === undefined
                  ? "—"
                  : formatTimestamp(BigInt(token.updated_at_ms), language)}
              </InformationField>
              <InformationField label={t("tokens.lastUsedAt")}>
                {token.last_used_at_ms === undefined
                  ? t("tokens.neverUsed")
                  : formatTimestamp(BigInt(token.last_used_at_ms), language)}
              </InformationField>
              <InformationField label={t("tokens.remark")}>
                {token.remark || "—"}
              </InformationField>
            </InformationFields>

            <div className="flex flex-col gap-2">
              <div className="text-ui color-muted">
                {t("tokens.permissions")}
              </div>
              {token.type === "join" ? (
                <div className="text-table">
                  <code>POST /api/v2/agent/create</code>
                </div>
              ) : token.scopes.length === 0 ? (
                <span className="text-table color-muted">—</span>
              ) : (
                <div className="flex flex-wrap gap-2">
                  {token.scopes.map((scope) => (
                    <Badge key={scope} variant="outline">
                      {formatScopeLabel(
                        scope,
                        (moduleId) => {
                          const labelKey = getModuleLabelKey(moduleId)
                          return labelKey ? t(labelKey) : moduleId
                        },
                        t("tokens.readColumn"),
                        t("tokens.writeColumn")
                      )}
                    </Badge>
                  ))}
                </div>
              )}
            </div>

            {token.type === "mcp" && (
              <CodeBlock
                label={t("tokens.mcpConfigLabel")}
                value={buildMCPConfigSnippet("<YOUR_MCP_TOKEN>")}
                copyLabel={t("common.actions.copy")}
              />
            )}
            {token.type === "api" && (
              <CodeBlock
                label={t("tokens.apiExampleLabel")}
                value={buildAPISnippet("<YOUR_API_TOKEN>")}
                copyLabel={t("common.actions.copy")}
              />
            )}
            {token.type === "join" && (
              <CodeBlock
                label={t("tokens.joinExampleLabel")}
                value={buildJoinSnippet("<YOUR_JOIN_TOKEN>")}
                copyLabel={t("common.actions.copy")}
              />
            )}
          </div>
        )}

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t("tokens.close")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
