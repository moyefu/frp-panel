import { BoxIcon, MonitorIcon, TerminalIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { cn } from "cn"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import type { AgentRuntimeEnv } from "@/lib/api/agent"
import {
  getContainerLabel,
  getOSIconKind,
  getOSLabel,
  getOSPlatformDetail,
  getRuntimeSummary,
} from "@/lib/agent-runtime"
import type { OSIconKind } from "@/lib/agent-runtime"

export function AgentOSIcon({
  kind,
  className,
}: {
  kind: OSIconKind
  className?: string
}) {
  const iconClass = cn("size-3 shrink-0", className)
  switch (kind) {
    case "windows":
      return (
        <svg
          viewBox="0 0 16 16"
          fill="currentColor"
          className={iconClass}
          aria-hidden="true"
        >
          <path d="M1.5 2.75 7.25 1.9v5.4H1.5v-4.55Zm6.75-.98L14.5.9v6.4H8.25V1.77ZM1.5 8.7h5.75v5.4l-5.75-.85V8.7Zm6.75 0H14.5v6.4l-6.25-.87V8.7Z" />
        </svg>
      )
    case "macos":
      return (
        <svg
          viewBox="0 0 16 16"
          fill="currentColor"
          className={iconClass}
          aria-hidden="true"
        >
          <path d="M11.18 8.38c-.02-1.45 1.19-2.16 1.24-2.19-.68-.99-1.73-1.13-2.1-1.14-.88-.09-1.74.53-2.19.53-.46 0-1.16-.52-1.91-.5-.98.01-1.88.58-2.38 1.46-1.02 1.77-.26 4.39.73 5.82.48.7 1.06 1.49 1.82 1.46.73-.03 1.01-.47 1.9-.47.88 0 1.14.47 1.91.45.79-.01 1.28-.71 1.76-1.41.56-.81.79-1.6.8-1.64-.02-.01-1.51-.58-1.58-2.37ZM9.74 3.92c.4-.49.68-1.16.6-1.84-.58.02-1.3.39-1.72.88-.37.43-.7 1.12-.61 1.78.65.05 1.32-.33 1.73-.82Z" />
        </svg>
      )
    case "ubuntu":
      return (
        <svg
          viewBox="0 0 16 16"
          fill="none"
          className={iconClass}
          aria-hidden="true"
        >
          <circle
            cx="8"
            cy="8"
            r="4.25"
            stroke="currentColor"
            strokeWidth="1.5"
          />
          <circle cx="8" cy="2.1" r="1.35" fill="currentColor" />
          <circle cx="2.9" cy="10.95" r="1.35" fill="currentColor" />
          <circle cx="13.1" cy="10.95" r="1.35" fill="currentColor" />
        </svg>
      )
    case "debian":
      return (
        <svg
          viewBox="0 0 16 16"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.45"
          strokeLinecap="round"
          strokeLinejoin="round"
          className={iconClass}
          aria-hidden="true"
        >
          <path d="M9.6 13.7C5.8 14.3 2.5 11.4 2.5 7.7c0-3.2 2.6-5.7 5.8-5.7 2.8 0 5.1 2 5.1 4.6 0 2.1-1.6 3.7-3.6 3.7-1.6 0-2.9-1.1-2.9-2.6 0-1.2.9-2.1 2-2.1.8 0 1.4.5 1.4 1.2" />
        </svg>
      )
    case "alpine":
      return (
        <svg
          viewBox="0 0 16 16"
          fill="currentColor"
          className={iconClass}
          aria-hidden="true"
        >
          <path d="M8 2.2 14.2 13H11L8 7.7 5 13H1.8L8 2.2Zm0 7.1L10.1 13H5.9L8 9.3Z" />
        </svg>
      )
    case "arch":
      return (
        <svg
          viewBox="0 0 16 16"
          fill="currentColor"
          className={iconClass}
          aria-hidden="true"
        >
          <path d="M8 1.5c-.6 1.5-1.1 2.6-2 4.3.5.5 1 .9 1.6 1.2-.6-.2-1.2-.5-1.9-.9-1.2 2.2-2.6 4.7-4.2 7.9 1.6-.9 3.1-1.5 4.4-1.8-.1-.3-.1-.6-.1-1 0-1.4.9-2.5 2.2-2.5s2.2 1.1 2.2 2.5c0 .4 0 .7-.1 1 1.3.3 2.8.9 4.4 1.8-1.9-3.7-3.5-6.6-4.7-8.8-.5.3-1 .5-1.5.7.6-.4 1-.8 1.4-1.3-.6-1.1-1.1-2.1-1.7-3.1Z" />
        </svg>
      )
    case "linux":
      return <TerminalIcon className={iconClass} aria-hidden="true" />
    default:
      return <MonitorIcon className={iconClass} aria-hidden="true" />
  }
}

export function AgentRuntimeMeta({
  runtimeEnv,
}: {
  runtimeEnv?: AgentRuntimeEnv
}) {
  const { t } = useTranslation()
  const osLabel = getOSLabel(runtimeEnv)
  const containerLabel = getContainerLabel(runtimeEnv, t)
  if (!runtimeEnv || (!osLabel && !containerLabel)) return null

  const iconKind = getOSIconKind(runtimeEnv)
  const platformDetail = getOSPlatformDetail(runtimeEnv)
  const runtimeSummary = getRuntimeSummary(runtimeEnv, t)
  const binaryTypeLabel =
    runtimeEnv.binary_type === "agent-lite"
      ? t("agent.runtime.binaryAgentLite")
      : runtimeEnv.binary_type === "agent"
        ? t("agent.runtime.binaryAgent")
        : runtimeEnv.binary_type === "full"
          ? t("agent.runtime.binaryFull")
          : undefined

  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <span
            tabIndex={0}
            className="inline-flex max-w-full cursor-default items-center gap-1 text-[11px] leading-tight text-muted-foreground outline-none hover:text-foreground focus-visible:text-foreground"
          />
        }
      >
        <AgentOSIcon kind={iconKind} className="size-3 shrink-0 opacity-80" />
        {osLabel && <span className="min-w-0 truncate">{osLabel}</span>}
        {containerLabel && (
          <span className="inline-flex shrink-0 items-center gap-0.5 text-muted-foreground/90">
            {osLabel && <span aria-hidden="true">·</span>}
            <BoxIcon className="size-2.5 shrink-0" aria-hidden="true" />
            <span>{containerLabel}</span>
          </span>
        )}
      </TooltipTrigger>
      <TooltipContent
        side="bottom"
        align="start"
        className="max-w-72 flex-col items-start gap-1.5 px-3 py-2 text-left"
      >
        <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-[11px] leading-snug">
          <dt className="text-background/70">{t("agent.detail.platform")}</dt>
          <dd className="font-medium break-all">{platformDetail || osLabel}</dd>
          <dt className="text-background/70">{t("agent.runtime.label")}</dt>
          <dd className="font-medium">{runtimeSummary}</dd>
          {binaryTypeLabel && (
            <>
              <dt className="text-background/70">
                {t("agent.runtime.binaryType")}
              </dt>
              <dd className="font-medium">{binaryTypeLabel}</dd>
            </>
          )}
          {runtimeEnv.has_workerd !== undefined && (
            <>
              <dt className="text-background/70">workerd</dt>
              <dd
                className={
                  runtimeEnv.has_workerd
                    ? "font-medium text-emerald-400 dark:text-emerald-700"
                    : "font-medium text-amber-300 dark:text-amber-700"
                }
              >
                {t(
                  runtimeEnv.has_workerd
                    ? "agent.runtime.installed"
                    : "agent.runtime.notInstalled"
                )}
              </dd>
            </>
          )}
          {runtimeEnv.has_wireguard !== undefined && (
            <>
              <dt className="text-background/70">WireGuard</dt>
              <dd
                className={
                  runtimeEnv.has_wireguard
                    ? "font-medium text-emerald-400 dark:text-emerald-700"
                    : "font-medium text-amber-300 dark:text-amber-700"
                }
              >
                {t(
                  runtimeEnv.has_wireguard
                    ? "agent.runtime.installed"
                    : "agent.runtime.notInstalled"
                )}
              </dd>
            </>
          )}
        </dl>
      </TooltipContent>
    </Tooltip>
  )
}
