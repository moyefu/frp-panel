import {
  useLayoutEffect,
  useRef,
  useSyncExternalStore,
  type RefObject,
} from "react"
import { useStore } from "@nanostores/react"
import { useTranslation } from "react-i18next"
import {
  EraserIcon,
  PaletteIcon,
  RefreshCwIcon,
  UnplugIcon,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { $appearance } from "@/lib/appearance/preferences"
import {
  $terminalAppearance,
  setTerminalAppearance,
  terminalThemeLabelKeys,
  terminalThemes,
  terminalThemeSwatches,
  type TerminalThemeId,
} from "@/lib/appearance/terminal-preferences"
import { AgentTerminalSession } from "@/lib/debug-terminal"
import {
  terminalKeySequence,
  type TerminalKey,
} from "@/lib/debug-terminal-input"
import { DebugPanel, DebugPanelAction } from "./debug-panel"
import "@xterm/xterm/css/xterm.css"

const keys: { key: TerminalKey | "ctrl"; label: string }[] = [
  { key: "esc", label: "Esc" },
  { key: "tab", label: "Tab" },
  { key: "ctrl", label: "Ctrl" },
  { key: "up", label: "↑" },
  { key: "down", label: "↓" },
  { key: "left", label: "←" },
  { key: "right", label: "→" },
  { key: "enter", label: "Enter" },
  { key: "ctrl-c", label: "Ctrl+C" },
  { key: "ctrl-d", label: "Ctrl+D" },
  { key: "ctrl-z", label: "Ctrl+Z" },
  { key: "home", label: "Home" },
  { key: "end", label: "End" },
]

function TerminalKeys({ session }: { session: AgentTerminalSession }) {
  const { t } = useTranslation()
  const snapshot = useSyncExternalStore(session.subscribe, session.getSnapshot)
  return (
    <div
      className="debug-terminal-keys"
      role="toolbar"
      aria-label={t("debug.terminal.keys")}
    >
      {keys.map(({ key, label }) => (
        <Button
          key={key}
          variant="outline"
          className="min-w-10 shrink-0 font-mono"
          disabled={snapshot.connection !== "connected"}
          aria-label={t(`debug.terminal.key.${key}`, { defaultValue: label })}
          aria-pressed={key === "ctrl" ? session.controlPending : undefined}
          onPointerDown={(event) => {
            event.preventDefault()
          }}
          onClick={() => {
            session.terminal.focus()
            if (key === "ctrl")
              session.setControlPending(!session.controlPending)
            else
              session.sendKey(
                terminalKeySequence(
                  key,
                  session.terminal.modes.applicationCursorKeysMode
                )
              )
          }}
        >
          {label}
        </Button>
      ))}
    </div>
  )
}

function TerminalThemeMenu({
  session,
  terminalHost,
}: {
  session: AgentTerminalSession
  terminalHost: RefObject<HTMLDivElement | null>
}) {
  const { t } = useTranslation()
  const terminalPrefs = useStore($terminalAppearance)
  const appearancePrefs = useStore($appearance)
  const isDocumentDark =
    appearancePrefs.mode === "dark" ||
    (appearancePrefs.mode === "system" &&
      typeof window !== "undefined" &&
      window.matchMedia("(prefers-color-scheme: dark)").matches)
  return (
    <DropdownMenu
      modal={false}
      onOpenChange={(open, details) => {
        if (
          !open &&
          details.reason === "outside-press" &&
          details.event instanceof Event &&
          details.event.target instanceof Node &&
          terminalHost.current?.contains(details.event.target)
        ) {
          requestAnimationFrame(() => session.terminal.focus())
        }
      }}
    >
      <DropdownMenuTrigger
        render={
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("appearance.terminal.theme")}
            title={t("appearance.terminal.theme")}
          />
        }
      >
        <PaletteIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        finalFocus={(closeType) => closeType === "keyboard"}
        className="w-auto min-w-44 text-ui"
      >
        <DropdownMenuGroup>
          <DropdownMenuLabel>{t("appearance.terminal.theme")}</DropdownMenuLabel>
          <DropdownMenuRadioGroup
            value={terminalPrefs.theme}
            onValueChange={(value) => {
              if (typeof value === "string") {
                setTerminalAppearance({
                  ...terminalPrefs,
                  theme: value as TerminalThemeId,
                })
              }
            }}
          >
            {terminalThemes.map((themeId) => {
              const swatch = terminalThemeSwatches(themeId, isDocumentDark)
              return (
                <DropdownMenuRadioItem key={themeId} value={themeId}>
                  <span
                    aria-hidden="true"
                    className="inline-flex size-3.5 shrink-0 items-center justify-center border border-border/80"
                    style={{ backgroundColor: swatch.background }}
                  >
                    <span
                      className="size-1.5 rounded-full"
                      style={{ backgroundColor: swatch.accent }}
                    />
                  </span>
                  <span>{t(terminalThemeLabelKeys[themeId])}</span>
                </DropdownMenuRadioItem>
              )
            })}
          </DropdownMenuRadioGroup>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function AgentTerminal({
  session,
  name,
}: {
  session: AgentTerminalSession
  name: string
}) {
  const { t } = useTranslation()
  const viewport = useRef<HTMLDivElement>(null)
  const host = useRef<HTMLDivElement>(null)
  const snapshot = useSyncExternalStore(session.subscribe, session.getSnapshot)
  useLayoutEffect(() => session.attach(host.current!), [session])
  return (
    <div className="flex h-full min-h-0 flex-col">
      <DebugPanel
        name={`${name} · ${t("debug.terminal.title")}`}
        connection={snapshot.connection}
        actions={
          <>
            <TerminalThemeMenu session={session} terminalHost={viewport} />
            <DebugPanelAction
              label={t("debug.clear")}
              onClick={() => session.terminal.clear()}
            >
              <EraserIcon />
            </DebugPanelAction>
            <DebugPanelAction
              label={t("debug.reconnect")}
              onClick={session.connect}
            >
              <RefreshCwIcon />
            </DebugPanelAction>
            <DebugPanelAction
              label={t("debug.disconnect")}
              onClick={session.disconnect}
              disabled={snapshot.connection === "disconnected"}
              disabledReason={t("debug.terminal.alreadyDisconnected")}
            >
              <UnplugIcon />
            </DebugPanelAction>
          </>
        }
        message={
          snapshot.connection === "error" && (
            <p
              role="alert"
              className="border-b px-2 py-1 text-ui color-destructive"
            >
              {t("debug.terminal.failed")}
            </p>
          )
        }
        footer={
          <>
            <span className="min-w-0 truncate">{name}</span>
            <span>
              {session.controlPending
                ? t("debug.terminal.ctrlPending")
                : `${session.terminal.cols} × ${session.terminal.rows} · UTF-8`}
            </span>
          </>
        }
      >
        <div
          ref={viewport}
          className="debug-terminal-viewport flex min-h-0 flex-1 flex-col overflow-hidden px-2 pt-2 text-terminal"
        >
          <div ref={host} className="min-h-0 flex-1 overflow-hidden" />
        </div>
      </DebugPanel>
      <TerminalKeys session={session} />
    </div>
  )
}
