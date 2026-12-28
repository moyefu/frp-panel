import assert from "node:assert/strict"
import { test } from "node:test"
import {
  parseTerminalAppearance,
  defaultTerminalAppearance,
  resolveTerminalTheme,
  $terminalAppearance,
  initializeTerminalAppearance,
  setTerminalAppearance,
} from "./terminal-preferences"

test("terminal text preferences persist separately and reject invalid values", () => {
  const stored = new Map<string, string>([
    ["frp-panel.appearance", '{"bodyFont":"system"}'],
  ])
  const events = new EventTarget()
  Object.assign(globalThis, {
    window: {
      addEventListener: events.addEventListener.bind(events),
      removeEventListener: events.removeEventListener.bind(events),
      localStorage: {
        getItem: (key: string) => stored.get(key),
        setItem: (key: string, value: string) => stored.set(key, value),
      },
    },
  })
  assert.deepEqual(
    parseTerminalAppearance({
      theme: "unknown",
      font: "serif",
      fontSize: 0,
      lineHeight: 0,
    }),
    defaultTerminalAppearance
  )
  assert.deepEqual(
    parseTerminalAppearance({ font: "system", fontSize: 14, lineHeight: 1.4 }),
    { theme: "auto", font: "system", fontSize: 14, lineHeight: 1.4 }
  )
  initializeTerminalAppearance()
  assert.equal($terminalAppearance.get().fontSize, 12)
  assert.equal($terminalAppearance.get().theme, "auto")
  setTerminalAppearance({
    theme: "dracula",
    font: "system",
    fontSize: 64.5,
    lineHeight: 1.2,
  })
  initializeTerminalAppearance()
  assert.deepEqual($terminalAppearance.get(), {
    theme: "dracula",
    font: "system",
    fontSize: 64.5,
    lineHeight: 1.2,
  })
  assert.equal(stored.get("frp-panel.appearance"), '{"bodyFont":"system"}')
  stored.set(
    "frp-panel.terminal-appearance",
    JSON.stringify({ font: "jetbrains-mono", fontSize: 16, lineHeight: 1.1 })
  )
  events.dispatchEvent(
    Object.assign(new Event("storage"), {
      key: "frp-panel.terminal-appearance",
      storageArea: window.localStorage,
    })
  )
  assert.equal($terminalAppearance.get().fontSize, 16)
  assert.equal($terminalAppearance.get().theme, "auto")
})

test("resolveTerminalTheme applies calibrated ANSI palettes and presets", () => {
  const light = resolveTerminalTheme("auto", {
    background: "rgb(255, 255, 255)",
    foreground: "rgb(24, 24, 27)",
    selectionBackground: "rgb(244, 244, 245)",
    isDark: false,
  })
  assert.equal(light.background, "rgb(255, 255, 255)")
  assert.equal(light.foreground, "rgb(24, 24, 27)")
  assert.equal(light.brightYellow, "#a16207")

  const dark = resolveTerminalTheme("auto", {
    background: "rgb(10, 10, 10)",
    foreground: "rgb(250, 250, 250)",
    selectionBackground: "rgb(39, 39, 42)",
    isDark: true,
  })
  assert.equal(dark.brightYellow, "#fde047")

  const ps = resolveTerminalTheme("powershell", {
    background: "rgb(255, 255, 255)",
    foreground: "rgb(24, 24, 27)",
    selectionBackground: "rgb(244, 244, 245)",
    isDark: false,
  })
  assert.equal(ps.background, "#012456")
  assert.equal(ps.brightYellow, "#f9f1a5")
})
