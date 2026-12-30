import { useState } from "react"
import { useStore } from "@nanostores/react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { DownloadIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { platformOptions } from "@/lib/query/platform"
import { invalidateAPITokens } from "@/lib/query/api-token"
import { downloadBlob } from "@/lib/utils"
import {
  $connectionPreferences,
  resolveConnectionPreferences,
} from "@/lib/connection-preferences"
import { $session, isSessionCurrent } from "@/lib/api/session"
import { createAPIToken, signToken } from "@/lib/api/user"
import { CreateAPITokenRequest, SignTokenRequest } from "@/lib/pb/api_auth"
import {
  buildAgentDockerJoin,
  getAgentConnectionDefaults,
} from "@/lib/agent-deploy"
import type { AgentDeploySettings } from "@/lib/agent-deploy"
import {
  GITHUB_PROXY_CUSTOM,
  GITHUB_PROXY_DIRECT,
  GITHUB_PROXY_PRESETS,
  agentDockerImage,
  buildAgentScriptCommand,
  matchGithubProxyPreset,
} from "@/lib/agent-install"
import { CodeBlock } from "@/components/base/code-block"
import { RequestError } from "@/components/base/request-error"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Spinner } from "@/components/ui/spinner"
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
  FieldGroup,
} from "@/components/ui/field"
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectGroup,
  SelectItem,
} from "@/components/ui/select"

export function AgentJoinDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[calc(100dvh-2rem)] flex-col overflow-hidden text-body sm:max-w-2xl">
        {open && <AgentJoinForm onClose={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

// AgentJoinForm 收集加入参数、申请令牌并展示对应平台的输出。
function AgentJoinForm({ onClose }: { onClose: () => void }) {
  // 1. 读取表单和默认连接设置。
  const { t } = useTranslation()
  const localPreferences = useStore($connectionPreferences)
  const session = useStore($session)
  const queryClient = useQueryClient()
  const platform = useQuery(platformOptions)
  const preference = resolveConnectionPreferences(platform.data)
  const [target, setTarget] = useState<AgentDeploySettings["system"] | "docker">(
    "linux"
  )
  const [apiDraft, setApiDraft] = useState<string>()
  const [rpcDraft, setRpcDraft] = useState<string>()
  const [dockerImageDraft, setDockerImage] = useState<string>()
  const [installService, setInstallService] = useState(true)
  const [binaryType, setBinaryType] = useState<"agent" | "agent-lite">("agent")
  const [proxyDraft, setProxyDraft] = useState<string>()
  const dockerImage =
    dockerImageDraft ?? agentDockerImage(platform.data?.agentReleaseTag)
  const [tokenPurpose, setTokenPurpose] = useState("")
  const [nodeName, setNodeName] = useState("")
  const [ephemeral, setEphemeral] = useState(false)
  const [expires, setExpires] = useState("24")
  const [token, setToken] = useState("")
  const [error, setError] = useState<unknown>()
  const [revealed, setRevealed] = useState(false)
  const isDocker = target === "docker"
  const isPersistent = expires === "persistent"
  const apiUrl = apiDraft ?? preference.apiUrl
  const activeGithubProxy =
    proxyDraft !== undefined ? proxyDraft : preference.githubProxyUrl
  const matchedGithubProxy = matchGithubProxyPreset(activeGithubProxy)
  const githubProxyItems = [
    ...GITHUB_PROXY_PRESETS.map((preset) => ({
      value: preset.url,
      label: preset.label,
    })),
    { value: GITHUB_PROXY_DIRECT, label: t("agentAccess.githubProxyDirect") },
    ...(matchedGithubProxy === GITHUB_PROXY_CUSTOM
      ? [{ value: GITHUB_PROXY_CUSTOM, label: activeGithubProxy }]
      : []),
  ]
  const defaults = getAgentConnectionDefaults(apiUrl, {
    preferredRPCURL: rpcDraft ?? localPreferences.rpcUrl,
    advertisedRPCURL: platform.data?.agentRpcUrl,
    masterRPCHost: platform.data?.masterRpcHost,
    masterRPCPort: platform.data?.masterRpcPort,
    apiOverridden: apiDraft !== undefined || !!localPreferences.apiUrl,
  })
  const settings: AgentDeploySettings = {
    method: "run",
    system: isDocker ? "linux" : target,
    architecture: "amd64",
    apiUrl,
    rpcUrl: rpcDraft ?? defaults.rpcUrl,
    binaryPath: target === "windows" ? ".\\frp-panel.exe" : "./frp-panel",
    dockerImage,
    binaryUrl: "",
    tlsRPC: defaults.tlsRPC,
    tlsSkipVerify: defaults.tlsSkipVerify,
  }
  // 2. 校验当前平台的输出参数，并按有效期签发对应令牌。
  const join = { joinToken: token, settings, name: nodeName.trim(), ephemeral }
  const dockerJoin = isDocker ? buildAgentDockerJoin(join) : undefined
  const deployCommand = isDocker
    ? undefined
    : buildAgentScriptCommand({
        ...join,
        mode: installService ? "join-install" : "run",
        releaseTag: platform.data?.agentReleaseTag || "latest",
        githubProxy: activeGithubProxy,
        binaryType: target === "linux" ? binaryType : "agent",
      })
  const outputKind = isDocker ? dockerJoin!.kind : deployCommand!.kind
  const issues = isDocker
    ? dockerJoin!.kind === "invalid"
      ? dockerJoin!.issues
      : {}
    : deployCommand!.kind === "invalid"
      ? deployCommand!.issues
      : {}
  const purposeMissing = isPersistent && !tokenPurpose.trim()
  const mutation = useMutation({
    mutationKey: ["agents", "joinToken"],
    mutationFn: async (origin: typeof session) => {
      const response = await (isPersistent
        ? createAPIToken(
            CreateAPITokenRequest.create({ name: tokenPurpose.trim() })
          )
        : signToken(
            SignTokenRequest.create({
              expiresIn: BigInt(Number(expires) * 3600),
              permissions: [{ method: "POST", path: "/api/v2/agent/create" }],
            })
          ))
      if (!isSessionCurrent(origin)) return
      if (!response.token) throw Error(t("common.errors.emptyResponse"))
      setToken(response.token)
      setRevealed(false)
      if (isPersistent) void invalidateAPITokens(queryClient)
    },
  })
  async function generate() {
    if (mutation.isPending || outputKind !== "ready" || purposeMissing) return
    const origin = session
    setError(undefined)
    setToken("")
    try {
      await mutation.mutateAsync(origin)
    } catch (failure) {
      if (isSessionCurrent(origin)) setError(failure)
    }
  }
  const expirationOptions = [
    { value: "1", label: t("agentAccess.oneHour") },
    { value: "24", label: t("agentAccess.oneDay") },
    { value: "168", label: t("agentAccess.oneWeek") },
    { value: "persistent", label: t("agentAccess.persistent") },
  ]
  const deployFields = [
    { key: "apiUrl", label: t("agent.deploy.apiUrl"), setValue: setApiDraft },
    { key: "rpcUrl", label: t("agent.deploy.rpcUrl"), setValue: setRpcDraft },
    ...(isDocker
      ? [
          {
            key: "dockerImage" as const,
            label: t("agent.deploy.dockerImage"),
            setValue: setDockerImage,
          },
        ]
      : []),
  ] as const

  // 3. 显示加入表单及可复制的输出。
  return (
    <>
      <DialogHeader>
        <DialogTitle className="text-section">
          {t("agentAccess.join")}
        </DialogTitle>
        <DialogDescription className="text-ui">
          {t("agentAccess.joinHint")}
        </DialogDescription>
      </DialogHeader>
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto pr-1">
      <FieldGroup>
        <Field>
          <FieldLabel className="text-ui">
            {t("agentAccess.outputPlatform")}
          </FieldLabel>
          <ToggleGroup
            variant="outline"
            value={[target]}
            onValueChange={(values) => {
              if (
                values[0] === "linux" ||
                values[0] === "windows" ||
                values[0] === "darwin" ||
                values[0] === "docker"
              ) {
                setTarget(values[0])
              }
            }}
          >
            <ToggleGroupItem value="linux">Linux</ToggleGroupItem>
            <ToggleGroupItem value="darwin">macOS</ToggleGroupItem>
            <ToggleGroupItem value="windows">Windows</ToggleGroupItem>
            <ToggleGroupItem value="docker">Docker</ToggleGroupItem>
          </ToggleGroup>
        </Field>
        {deployFields.map(({ key, label, setValue }) => (
          <Field key={key} data-invalid={!!issues[key]}>
            <FieldLabel className="text-ui" htmlFor={`join-${key}`}>
              {label}
            </FieldLabel>
            <Input
              id={`join-${key}`}
              value={settings[key]}
              placeholder={
                key === "dockerImage"
                  ? "ghcr.io/moyefu/frp-panel:latest"
                  : undefined
              }
              required
              aria-invalid={!!issues[key]}
              onChange={(event) => setValue(event.target.value)}
            />
            {issues[key] && (
              <FieldError className="text-ui">
                {t(`agent.deploy.validation.${issues[key]}`)}
              </FieldError>
            )}
          </Field>
        ))}
        {!isDocker && (
          <>
            {target === "linux" && (
              <Field>
                <FieldLabel className="text-ui">
                  {t("agentAccess.binaryType")}
                </FieldLabel>
                <ToggleGroup
                  variant="outline"
                  value={[binaryType]}
                  onValueChange={(values) => {
                    if (values[0] === "agent" || values[0] === "agent-lite") {
                      setBinaryType(values[0])
                    }
                  }}
                >
                  <ToggleGroupItem value="agent">
                    {t("agent.runtime.binaryAgent")}
                  </ToggleGroupItem>
                  <ToggleGroupItem value="agent-lite">
                    {t("agent.runtime.binaryAgentLite")}
                  </ToggleGroupItem>
                </ToggleGroup>
                <FieldDescription className="text-ui">
                  {t("agentAccess.binaryTypeHint")}
                </FieldDescription>
              </Field>
            )}
            <Field>
              <FieldLabel className="text-ui" htmlFor="join-github-proxy">
                {t("agentAccess.githubProxy")}
              </FieldLabel>
              <Select
                value={matchedGithubProxy}
                items={githubProxyItems}
                onValueChange={(value) => {
                  if (value === GITHUB_PROXY_DIRECT) setProxyDraft("")
                  else if (value && value !== GITHUB_PROXY_CUSTOM)
                    setProxyDraft(value)
                }}
              >
                <SelectTrigger
                  id="join-github-proxy"
                  className="w-full"
                  aria-label={t("agentAccess.githubProxy")}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {githubProxyItems.map((item) => (
                      <SelectItem key={item.value} value={item.value}>
                        {item.label}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
            <Field orientation="horizontal">
              <Checkbox
                id="join-install-service"
                checked={installService}
                onCheckedChange={setInstallService}
              />
              <FieldLabel className="text-ui" htmlFor="join-install-service">
                {t("agentAccess.joinInstallService")}
              </FieldLabel>
            </Field>
          </>
        )}
        <Field>
          <FieldLabel className="text-ui">
            {t("agentAccess.expires")}
          </FieldLabel>
          <Select
            value={expires}
            disabled={mutation.isPending}
            items={expirationOptions}
            onValueChange={(value) => {
              if (value) {
                setExpires(value)
                setToken("")
                setError(undefined)
              }
            }}
          >
            <SelectTrigger aria-label={t("agentAccess.expires")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                {expirationOptions.map(({ value, label }) => (
                  <SelectItem value={value} key={value}>
                    {label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
          <FieldDescription className="text-ui">
            {t("agentAccess.tokenPermission")}
          </FieldDescription>
        </Field>
        {isPersistent && (
          <Field>
            <FieldLabel className="text-ui" htmlFor="join-token-purpose">
              {t("agentAccess.tokenPurpose")}
            </FieldLabel>
            <Input
              id="join-token-purpose"
              value={tokenPurpose}
              required
              disabled={mutation.isPending}
              onChange={(event) => {
                setTokenPurpose(event.target.value)
                setToken("")
                setError(undefined)
              }}
            />
          </Field>
        )}
        <Field>
          <FieldLabel className="text-ui" htmlFor="join-node-name">
            {t("agentAccess.nodeName")}
          </FieldLabel>
          <Input
            id="join-node-name"
            value={nodeName}
            onChange={(event) => setNodeName(event.target.value)}
          />
          <FieldDescription className="text-ui">
            {t("agentAccess.nodeNameHint")}
          </FieldDescription>
        </Field>
        <Field orientation="horizontal">
          <Checkbox
            id="join-ephemeral"
            checked={ephemeral}
            onCheckedChange={setEphemeral}
          />
          <FieldLabel className="text-ui" htmlFor="join-ephemeral">
            {t("agentAccess.ephemeralHint")}
          </FieldLabel>
        </Field>
      </FieldGroup>
      {!!platform.error && (
        <RequestError
          error={platform.error}
          onRetry={() => void platform.refetch()}
        />
      )}
      {!!error && <RequestError error={error} />}
      {token && outputKind === "ready" && (
        <div className="flex min-w-0 flex-col gap-2">
          <div className="flex flex-wrap justify-end gap-2">
            {isDocker && dockerJoin?.kind === "ready" && (
              <Button
                variant="outline"
                onClick={() =>
                  downloadBlob(
                    new Blob([dockerJoin.composeYAML + "\n"], {
                      type: "text/yaml;charset=utf-8",
                    }),
                    "docker-compose.yml"
                  )
                }
              >
                <DownloadIcon data-icon="inline-start" />
                {t("agentAccess.downloadCompose")}
              </Button>
            )}
            <Button
              variant="outline"
              onClick={() => setRevealed((value) => !value)}
            >
              {t(revealed ? "agent.deploy.hide" : "agent.deploy.reveal")}
            </Button>
          </div>
          {isDocker && dockerJoin?.kind === "ready" ? (
            <>
              <CodeBlock
                value={dockerJoin.runCommand}
                displayValue={
                  revealed ? dockerJoin.runCommand : dockerJoin.maskedRunCommand
                }
                label={t("agentAccess.dockerRunCommand")}
                copyLabel={t("agent.deploy.copy")}
              />
              <CodeBlock
                value={dockerJoin.composeYAML}
                displayValue={
                  revealed
                    ? dockerJoin.composeYAML
                    : dockerJoin.maskedComposeYAML
                }
                label={t("agentAccess.dockerComposeYAML")}
                copyLabel={t("agent.deploy.copy")}
              />
            </>
          ) : (
            deployCommand?.kind === "ready" && (
              <CodeBlock
                value={deployCommand.command}
                displayValue={
                  revealed ? deployCommand.command : deployCommand.maskedCommand
                }
                label={t("agentAccess.joinCommand")}
                copyLabel={t("agent.deploy.copy")}
              />
            )
          )}
          {target === "windows" && (
            <p className="text-ui color-muted">
              {t("agent.deploy.windowsPowerShellHint")}
            </p>
          )}
          <p className="text-ui color-muted">{t("agentAccess.joinSaved")}</p>
        </div>
      )}
      </div>
      <DialogFooter>
        <Button variant="outline" onClick={onClose}>
          {t("common.actions.cancel")}
        </Button>
        <Button
          disabled={
            mutation.isPending || outputKind !== "ready" || purposeMissing
          }
          onClick={() => void generate()}
        >
          {mutation.isPending && <Spinner aria-label={t("common.loading")} />}
          {isDocker
            ? t(
                token
                  ? "agentAccess.regenerateDocker"
                  : "agentAccess.generateDocker"
              )
            : t(token ? "agentAccess.regenerate" : "agentAccess.generate")}
        </Button>
      </DialogFooter>
    </>
  )
}
