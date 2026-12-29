import { useState } from "react"
import { useStore } from "@nanostores/react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { PlusIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { useSearchParams } from "react-router"
import { formatTimestamp, type Locale } from "@/i18n"
import { ConfigurationChangeDialog } from "@/components/base/configuration-change-dialog"
import { ConfigurationLayout } from "@/components/base/configuration-layout"
import { DataTable, type DataTableColumn } from "@/components/base/data-table"
import { DataTableActions } from "@/components/base/data-table-actions"
import { DeleteImpactDialog } from "@/components/base/delete-impact-dialog"
import { ListEmpty } from "@/components/base/list-empty"
import { RequestError } from "@/components/base/request-error"
import { ScrollableTabsList } from "@/components/base/scrollable-tabs-list"
import { StatusBadge } from "@/components/base/status-badge"
import { Button } from "@/components/ui/button"
import {
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu"
import { FieldDescription } from "@/components/ui/field"
import { Tabs, TabsContent, TabsTrigger } from "@/components/ui/tabs"
import { $session, isSessionCurrent } from "@/lib/api/session"
import {
  deleteToken,
  restoreToken,
  revokeToken,
  type TokenInfo,
  type TokenType,
} from "@/lib/api/token"
import { notifyFailure, notifySuccess } from "@/lib/notify"
import { apiTokenOptions, invalidateAPITokens } from "@/lib/query/api-token"
import { updateOverflowTitle } from "@/lib/utils"
import { TokenFormDialog } from "./token-form-dialog"
import {
  tokenTypeDescriptions,
  tokenTypeLabels,
} from "./token-i18n"
import { TokenViewDialog } from "./token-view-dialog"

const TOKEN_TABS: TokenType[] = ["api", "join", "mcp"]

function parseTokenTab(raw: string | null): TokenType {
  if (raw === "join" || raw === "mcp" || raw === "api") return raw
  return "api"
}

const emptyDeleteImpact = {
  impact: { mode: "free" as const, dependents: [], total: 0 },
  isPending: false,
  error: undefined,
  refetch: () => {},
}

export function TokenSettings() {
  const { t, i18n } = useTranslation()
  const language = i18n.language as Locale
  const session = useStore($session)
  const queryClient = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const activeTab = parseTokenTab(searchParams.get("tab"))

  const query = useQuery(apiTokenOptions)
  const allTokens = query.data?.tokens ?? []
  const filteredTokens = allTokens.filter((tok) => tok.type === activeTab)

  const [viewing, setViewing] = useState<TokenInfo>()
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<TokenInfo>()
  const [revoking, setRevoking] = useState<TokenInfo>()
  const [deleting, setDeleting] = useState<TokenInfo>()

  const revokeMutation = useMutation({
    mutationFn: ({ id }: { id: string; origin: typeof session }) =>
      revokeToken(id),
    onSuccess: (_, { origin }) => {
      if (!isSessionCurrent(origin)) return
      setRevoking(undefined)
      notifySuccess(t("tokens.revokedSuccess"))
      return invalidateAPITokens(queryClient)
    },
  })

  const restoreMutation = useMutation({
    mutationFn: ({ id }: { id: string; origin: typeof session }) =>
      restoreToken(id),
    onSuccess: (_, { origin }) => {
      if (!isSessionCurrent(origin)) return
      notifySuccess(t("tokens.restoredSuccess"))
      return invalidateAPITokens(queryClient)
    },
    onError: (error, { origin }) => {
      if (!isSessionCurrent(origin)) return
      notifyFailure(error, t)
    },
  })

  const deleteMutation = useMutation({
    mutationFn: ({ id }: { id: string; origin: typeof session }) =>
      deleteToken(id),
    onSuccess: (_, { origin }) => {
      if (!isSessionCurrent(origin)) return
      setDeleting(undefined)
      notifySuccess(t("tokens.deletedSuccess"))
      return invalidateAPITokens(queryClient)
    },
  })

  const modulesForType = (type: TokenType) =>
    type === "api"
      ? (query.data?.catalog.api_modules ?? [])
      : type === "mcp"
        ? (query.data?.catalog.mcp_modules ?? [])
        : []

  const columns: DataTableColumn<TokenInfo>[] = [
    {
      id: "name",
      header: t("tokens.name"),
      cell: (token) => (
        <div className="flex max-w-64 min-w-0 flex-col">
          <div className="truncate" onMouseEnter={updateOverflowTitle}>
            {token.name}
          </div>
          {token.remark && (
            <div
              className="truncate text-ui color-muted"
              onMouseEnter={updateOverflowTitle}
            >
              {token.remark}
            </div>
          )}
        </div>
      ),
    },
    {
      id: "permissions",
      header: t("tokens.permissions"),
      cell: (token) => {
        if (token.type === "join") {
          return <code>POST /api/v2/agent/create</code>
        }
        return t("tokens.scopeCount", { count: token.scopes.length })
      },
    },
    {
      id: "prefix",
      header: t("tokens.prefix"),
      cell: (token) => (
        <span className="font-mono">
          {token.token_prefix || t("tokens.legacyPrefix")}
        </span>
      ),
    },
    {
      id: "createdAt",
      header: t("tokens.createdAt"),
      cell: (token) => formatTimestamp(BigInt(token.created_at_ms), language),
    },
    {
      id: "lastUsedAt",
      header: t("tokens.lastUsedAt"),
      cell: (token) =>
        token.last_used_at_ms === undefined
          ? t("tokens.neverUsed")
          : formatTimestamp(BigInt(token.last_used_at_ms), language),
    },
    {
      id: "expiresAt",
      header: t("tokens.expiresAt"),
      cell: (token) =>
        token.expires_at_ms === undefined
          ? t("tokens.neverExpires")
          : formatTimestamp(BigInt(token.expires_at_ms), language),
    },
    {
      id: "status",
      header: t("tokens.status"),
      cell: (token) => {
        if (token.revoked_at_ms !== undefined)
          return (
            <StatusBadge tone="destructive">{t("tokens.revoked")}</StatusBadge>
          )
        if (
          token.expires_at_ms !== undefined &&
          token.expires_at_ms <= query.dataUpdatedAt
        )
          return (
            <StatusBadge tone="neutral">{t("tokens.expired")}</StatusBadge>
          )
        return <StatusBadge tone="success">{t("tokens.valid")}</StatusBadge>
      },
    },
    {
      id: "actions",
      header: t("tokens.actions"),
      cell: (token) => {
        const isRevoked = token.revoked_at_ms !== undefined
        const busy =
          revokeMutation.isPending ||
          restoreMutation.isPending ||
          deleteMutation.isPending
        return (
          <DataTableActions
            label={t("tokens.actionsFor", { name: token.name })}
            disabled={busy}
          >
            <DropdownMenuGroup>
              <DropdownMenuItem onClick={() => setViewing(token)}>
                {t("tokens.view")}
              </DropdownMenuItem>
              {token.type !== "join" && (
                <DropdownMenuItem
                  onClick={() => {
                    setEditing(token)
                    setFormOpen(true)
                  }}
                >
                  {t("tokens.edit")}
                </DropdownMenuItem>
              )}
              {isRevoked ? (
                <DropdownMenuItem
                  onClick={() => {
                    if (isSessionCurrent(session))
                      restoreMutation.mutate({ id: token.id, origin: session })
                  }}
                >
                  {t("tokens.restore")}
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem
                  onClick={() => {
                    revokeMutation.reset()
                    setRevoking(token)
                  }}
                >
                  {t("tokens.revoke")}
                </DropdownMenuItem>
              )}
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              <DropdownMenuItem
                variant="destructive"
                onClick={() => setDeleting(token)}
              >
                {t("common.actions.delete")}
              </DropdownMenuItem>
            </DropdownMenuGroup>
          </DataTableActions>
        )
      },
    },
  ]

  return (
    <ConfigurationLayout title={t("tokens.title")}>
      <Tabs
        value={activeTab}
        className="min-w-0 gap-4"
        onValueChange={(next) => {
          const tab = parseTokenTab(String(next))
          setSearchParams(
            (prev) => {
              const updated = new URLSearchParams(prev)
              updated.set("tab", tab)
              return updated
            },
            { replace: true }
          )
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <ScrollableTabsList aria-label={t("tokens.title")}>
            {TOKEN_TABS.map((tab) => (
              <TabsTrigger key={tab} value={tab}>
                {t(tokenTypeLabels[tab])}
              </TabsTrigger>
            ))}
          </ScrollableTabsList>
          <Button
            onClick={() => {
              setEditing(undefined)
              setFormOpen(true)
            }}
          >
            <PlusIcon data-icon="inline-start" />
            {t("tokens.create")}
          </Button>
        </div>

        {TOKEN_TABS.map((tab) => (
          <TabsContent key={tab} value={tab} className="flex min-w-0 flex-col gap-4">
            <FieldDescription className="text-ui">
              {t(tokenTypeDescriptions[tab])}
            </FieldDescription>
            <DataTable
              caption={t(tokenTypeLabels[tab])}
              columns={columns}
              getRowId={(token) => token.id}
              result={
                query.isError
                  ? {
                      state: "error",
                      error: query.error,
                      rows: query.data
                        ? query.data.tokens.filter((tok) => tok.type === tab)
                        : undefined,
                    }
                  : query.isPending
                    ? { state: "loading" }
                    : { state: "ready", rows: filteredTokens }
              }
              empty={
                <ListEmpty
                  filtered={false}
                  title={t("tokens.empty", { type: t(tokenTypeLabels[tab]) })}
                  noMatchTitle=""
                  onClearFilters={() => {}}
                />
              }
              onRetry={() => void query.refetch()}
            />
          </TabsContent>
        ))}
      </Tabs>

      <TokenFormDialog
        open={formOpen}
        type={activeTab}
        editing={editing}
        modules={modulesForType(editing?.type ?? activeTab)}
        onOpenChange={(open) => {
          setFormOpen(open)
          if (!open) setEditing(undefined)
        }}
        onSaved={() => void invalidateAPITokens(queryClient)}
      />

      <TokenViewDialog
        token={viewing}
        nowMs={query.dataUpdatedAt}
        onOpenChange={(open) => {
          if (!open) setViewing(undefined)
        }}
      />

      <ConfigurationChangeDialog
        open={Boolean(revoking)}
        title={t("tokens.revokeTitle", { name: revoking?.name ?? "" })}
        description={t("tokens.revokeHint")}
        changes={[]}
        preview={
          revokeMutation.isError && <RequestError error={revokeMutation.error} />
        }
        confirmLabel={t("tokens.revoke")}
        pending={revokeMutation.isPending}
        destructive
        onConfirm={() => {
          if (revoking && isSessionCurrent(session))
            revokeMutation.mutate({ id: revoking.id, origin: session })
        }}
        onOpenChange={(open) => {
          if (!open) setRevoking(undefined)
        }}
      />

      <DeleteImpactDialog
        open={Boolean(deleting)}
        title={t("tokens.deleteTitle", { name: deleting?.name ?? "" })}
        description={t("tokens.deleteHint")}
        impact={emptyDeleteImpact}
        pending={deleteMutation.isPending}
        onDelete={async () => {
          if (!deleting || !isSessionCurrent(session)) return
          await deleteMutation.mutateAsync({
            id: deleting.id,
            origin: session,
          })
        }}
        onOpenChange={(open) => {
          if (!open) setDeleting(undefined)
        }}
      />
    </ConfigurationLayout>
  )
}
