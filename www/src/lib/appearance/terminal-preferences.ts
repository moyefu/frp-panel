import type { ITheme } from "@xterm/xterm"
import { atom, onMount } from "nanostores"

export const terminalThemes = [
  "auto",
  "dark",
  "light",
  "one-dark",
  "dracula",
  "powershell",
] as const

export type TerminalThemeId = (typeof terminalThemes)[number]

export type TerminalAppearance = {
  theme: TerminalThemeId
  font: "jetbrains-mono" | "system"
  fontSize: number
  lineHeight: number
}

export const terminalThemeLabelKeys = {
  auto: "appearance.terminal.themeAuto",
  dark: "appearance.terminal.themeDark",
  light: "appearance.terminal.themeLight",
  "one-dark": "appearance.terminal.themeOneDark",
  dracula: "appearance.terminal.themeDracula",
  powershell: "appearance.terminal.themePowerShell",
} as const satisfies Record<TerminalThemeId, string>

export const lightAnsiPalette: ITheme = {
  black: "#18181b",
  red: "#b91c1c",
  green: "#15803d",
  yellow: "#9a5b00",
  blue: "#1d4ed8",
  magenta: "#7e22ce",
  cyan: "#0e7490",
  white: "#52525b",
  brightBlack: "#52525b",
  brightRed: "#dc2626",
  brightGreen: "#166534",
  brightYellow: "#a16207",
  brightBlue: "#2563eb",
  brightMagenta: "#9333ea",
  brightCyan: "#0369a1",
  brightWhite: "#27272a",
}

export const darkAnsiPalette: ITheme = {
  black: "#27272a",
  red: "#f87171",
  green: "#4ade80",
  yellow: "#facc15",
  blue: "#60a5fa",
  magenta: "#c084fc",
  cyan: "#22d3ee",
  white: "#e4e4e7",
  brightBlack: "#71717a",
  brightRed: "#fca5a5",
  brightGreen: "#86efac",
  brightYellow: "#fde047",
  brightBlue: "#93c5fd",
  brightMagenta: "#d8b4fe",
  brightCyan: "#67e8f9",
  brightWhite: "#fafafa",
}

export const terminalThemePresets: Record<
  Exclude<TerminalThemeId, "auto">,
  ITheme
> = {
  dark: {
    background: "#18181b",
    foreground: "#e4e4e7",
    cursor: "#e4e4e7",
    cursorAccent: "#18181b",
    selectionBackground: "#3f3f46",
    ...darkAnsiPalette,
  },
  light: {
    background: "#ffffff",
    foreground: "#18181b",
    cursor: "#18181b",
    cursorAccent: "#ffffff",
    selectionBackground: "#d4d4d8",
    ...lightAnsiPalette,
  },
  "one-dark": {
    background: "#282c34",
    foreground: "#abb2bf",
    cursor: "#528bff",
    cursorAccent: "#282c34",
    selectionBackground: "#3e4451",
    black: "#282c34",
    red: "#e06c75",
    green: "#98c379",
    yellow: "#e5c07b",
    blue: "#61afef",
    magenta: "#c678dd",
    cyan: "#56b6c2",
    white: "#abb2bf",
    brightBlack: "#5c6370",
    brightRed: "#e06c75",
    brightGreen: "#98c379",
    brightYellow: "#e5c07b",
    brightBlue: "#61afef",
    brightMagenta: "#c678dd",
    brightCyan: "#56b6c2",
    brightWhite: "#ffffff",
  },
  dracula: {
    background: "#282a36",
    foreground: "#f8f8f2",
    cursor: "#f8f8f2",
    cursorAccent: "#282a36",
    selectionBackground: "#44475a",
    black: "#21222c",
    red: "#ff5555",
    green: "#50fa7b",
    yellow: "#f1fa8c",
    blue: "#bd93f9",
    magenta: "#ff79c6",
    cyan: "#8be9fd",
    white: "#f8f8f2",
    brightBlack: "#6272a4",
    brightRed: "#ff6e6e",
    brightGreen: "#69ff94",
    brightYellow: "#ffffa5",
    brightBlue: "#d6acff",
    brightMagenta: "#ff92df",
    brightCyan: "#a4ffff",
    brightWhite: "#ffffff",
  },
  powershell: {
    background: "#012456",
    foreground: "#eeedf0",
    cursor: "#f9f1a5",
    cursorAccent: "#012456",
    selectionBackground: "#264f78",
    black: "#0c0c0c",
    red: "#c50f1f",
    green: "#13a10e",
    yellow: "#c19c00",
    blue: "#3b78ff",
    magenta: "#b4009e",
    cyan: "#3a96dd",
    white: "#cccccc",
    brightBlack: "#767676",
    brightRed: "#e74856",
    brightGreen: "#16c60c",
    brightYellow: "#f9f1a5",
    brightBlue: "#61d6d6",
    brightMagenta: "#d670d6",
    brightCyan: "#61d6d6",
    brightWhite: "#f2f2f2",
  },
}

export function resolveTerminalTheme(
  themeId: TerminalThemeId,
  hostColors: {
    background: string
    foreground: string
    selectionBackground: string
    isDark: boolean
  }
): ITheme {
  if (themeId !== "auto") return terminalThemePresets[themeId]
  return {
    ...(hostColors.isDark ? darkAnsiPalette : lightAnsiPalette),
    background: hostColors.background,
    foreground: hostColors.foreground,
    cursor: hostColors.foreground,
    cursorAccent: hostColors.background,
    selectionBackground: hostColors.selectionBackground,
  }
}

export function terminalThemeSwatches(
  themeId: TerminalThemeId,
  isDocumentDark: boolean
): { background: string; foreground: string; accent: string } {
  const preset =
    themeId === "auto"
      ? terminalThemePresets[isDocumentDark ? "dark" : "light"]
      : terminalThemePresets[themeId]
  return {
    background: preset.background ?? "#18181b",
    foreground: preset.foreground ?? "#e4e4e7",
    accent: preset.brightYellow ?? preset.yellow ?? "#facc15",
  }
}

export const terminalFonts = {
  "jetbrains-mono": '"JetBrains Mono Variable", monospace',
  system: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
}
export const terminalLineHeights = [1, 1.1, 1.2, 1.4, 1.6]
export const defaultTerminalAppearance: TerminalAppearance = {
  theme: "auto",
  font: "jetbrains-mono",
  fontSize: 12,
  lineHeight: 1,
}
const storageKey = "frp-panel.terminal-appearance"
export const $terminalAppearance = atom<TerminalAppearance>(
  defaultTerminalAppearance
)

onMount($terminalAppearance, () => {
  initializeTerminalAppearance()
  // 在另一浏览器标签页调整外观时，已打开的终端同步应用设置。
  const update = (event: StorageEvent) => {
    if (
      event.storageArea === window.localStorage &&
      (event.key === storageKey || event.key === null)
    )
      initializeTerminalAppearance()
  }
  window.addEventListener("storage", update)
  return () => window.removeEventListener("storage", update)
})

export function parseTerminalAppearance(value: unknown): TerminalAppearance {
  const prefs = { ...defaultTerminalAppearance }
  if (!value || typeof value !== "object") return prefs
  const candidate = value as Record<string, unknown>
  if (
    typeof candidate.theme === "string" &&
    (terminalThemes as readonly string[]).includes(candidate.theme)
  )
    prefs.theme = candidate.theme as TerminalThemeId
  if (candidate.font === "system" || candidate.font === "jetbrains-mono")
    prefs.font = candidate.font
  if (
    typeof candidate.fontSize === "number" &&
    Number.isFinite(candidate.fontSize) &&
    candidate.fontSize > 0
  )
    prefs.fontSize = candidate.fontSize
  if (
    typeof candidate.lineHeight === "number" &&
    terminalLineHeights.includes(candidate.lineHeight)
  )
    prefs.lineHeight = candidate.lineHeight
  return prefs
}
export function initializeTerminalAppearance() {
  try {
    $terminalAppearance.set(
      parseTerminalAppearance(
        JSON.parse(window.localStorage.getItem(storageKey) || "null")
      )
    )
  } catch {
    $terminalAppearance.set({ ...defaultTerminalAppearance })
  }
}
export function setTerminalAppearance(prefs: TerminalAppearance) {
  const appearance = parseTerminalAppearance(prefs)
  $terminalAppearance.set(appearance)
  try {
    window.localStorage.setItem(storageKey, JSON.stringify(appearance))
  } catch {
    /* 存储被禁用时，终端仍应用本次设置。 */
  }
}
