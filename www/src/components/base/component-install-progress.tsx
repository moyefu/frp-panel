import { useTranslation } from "react-i18next"
import { isActiveInstallProgress } from "@/lib/api/agent"
import type { AgentInstallPhase, AgentInstallProgress } from "@/lib/api/agent"
import { Badge } from "@/components/ui/badge"
import { Spinner } from "@/components/ui/spinner"

const PHASE_LABEL_KEYS = {
  dispatched: "componentInstall.phases.dispatched",
  starting: "componentInstall.phases.starting",
  downloading: "componentInstall.phases.downloading",
  extracting: "componentInstall.phases.extracting",
  installing: "componentInstall.phases.installing",
  verifying: "componentInstall.phases.verifying",
  succeeded: "componentInstall.phases.succeeded",
  failed: "componentInstall.phases.failed",
} as const satisfies Record<AgentInstallPhase, string>

const PHASE_HINT_KEYS = {
  extracting: "componentInstall.hints.extracting",
  installing: "componentInstall.hints.installing",
  verifying: "componentInstall.hints.verifying",
} as const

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

export function ComponentInstallProgressCard({
  progress,
  pending,
}: {
  progress?: AgentInstallProgress
  pending: boolean
}) {
  const { t } = useTranslation()
  if (!pending && !progress) return null

  const effectivePhase: AgentInstallPhase =
    pending && (!progress || !isActiveInstallProgress(progress))
      ? "dispatched"
      : (progress?.phase ?? "dispatched")
  const active = effectivePhase !== "succeeded" && effectivePhase !== "failed"
  const percent =
    effectivePhase === "succeeded"
      ? 100
      : pending && (!progress || !isActiveInstallProgress(progress))
        ? 0
        : (progress?.percent ?? 0)
  const clampedPercent = Math.max(0, Math.min(100, percent))
  const hasKnownDownloadTotal =
    effectivePhase === "downloading" &&
    progress?.total_bytes !== undefined &&
    progress.total_bytes > 0
  const determinate =
    effectivePhase === "succeeded" ||
    effectivePhase === "failed" ||
    hasKnownDownloadTotal ||
    clampedPercent > 0
  const showPercent =
    effectivePhase === "succeeded" ||
    hasKnownDownloadTotal ||
    clampedPercent > 0

  const badgeClass =
    effectivePhase === "succeeded"
      ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
      : effectivePhase === "failed"
        ? "border-destructive/40 bg-destructive/10 text-destructive"
        : "border-primary/40 bg-primary/10 text-primary"

  const hintKey =
    effectivePhase === "extracting" ||
    effectivePhase === "installing" ||
    effectivePhase === "verifying"
      ? PHASE_HINT_KEYS[effectivePhase]
      : undefined

  return (
    <div
      role="status"
      aria-live="polite"
      className="flex flex-col gap-2 rounded border border-border/70 bg-muted/30 px-3 py-2.5 text-xs"
    >
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <Badge variant="outline" className={badgeClass}>
            {t(PHASE_LABEL_KEYS[effectivePhase])}
          </Badge>
          {active && <Spinner className="size-3 shrink-0" />}
        </div>
        {showPercent && (
          <span className="shrink-0 font-mono text-muted-foreground tabular-nums">
            {`${clampedPercent}%`}
          </span>
        )}
      </div>
      <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
        <div
          className={`h-full rounded-full ${
            determinate
              ? `transition-[width] duration-300 ${
                  effectivePhase === "succeeded"
                    ? "bg-emerald-500"
                    : effectivePhase === "failed"
                      ? "bg-destructive"
                      : "bg-primary"
                }`
              : "progress-indeterminate-bar bg-primary"
          }`}
          style={determinate ? { width: `${clampedPercent}%` } : undefined}
        />
      </div>
      {effectivePhase === "downloading" && progress && (
        <div className="font-mono text-muted-foreground tabular-nums">
          {progress.total_bytes && progress.total_bytes > 0
            ? `${formatBytes(progress.downloaded_bytes)} / ${formatBytes(progress.total_bytes)}`
            : formatBytes(progress.downloaded_bytes)}
          {progress.speed_bytes_per_sec && progress.speed_bytes_per_sec > 0
            ? ` · ${formatBytes(progress.speed_bytes_per_sec)}/s`
            : ""}
        </div>
      )}
      {hintKey && <div className="text-muted-foreground">{t(hintKey)}</div>}
      {effectivePhase === "succeeded" && progress?.executable_path && (
        <div className="font-mono break-all text-muted-foreground">
          {progress.executable_path}
        </div>
      )}
      {effectivePhase === "failed" && progress?.error && (
        <div className="break-all text-destructive">{progress.error}</div>
      )}
    </div>
  )
}
