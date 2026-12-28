import { useEffect, useState } from "react"
import { useStore } from "@nanostores/react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
  CardFooter,
} from "@/components/ui/card"
import {
  Dialog,
  DialogTrigger,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog"
import {
  Field,
  FieldGroup,
  FieldLabel,
  FieldDescription,
  FieldError,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import {
  $terminalAppearance,
  defaultTerminalAppearance,
  resolveTerminalTheme,
  setTerminalAppearance,
  terminalFonts,
  terminalLineHeights,
  terminalThemeLabelKeys,
  terminalThemes,
  terminalThemeSwatches,
  type TerminalThemeId,
} from "@/lib/appearance/terminal-preferences"
import {
  defaultAppearance,
  $appearance,
  setAppearance,
} from "@/lib/appearance/preferences"
import type { AppearancePreferences } from "@/lib/appearance/preferences"

const fonts = [
  { value: "noto-serif", label: "Noto Serif" },
  { value: "jetbrains-mono", label: "JetBrains Mono" },
  { value: "system", label: "system" },
] as const

function PreferenceField<K extends keyof AppearancePreferences>({
  name,
  label,
  options,
  description,
}: {
  name: K
  label: string
  options: readonly { value: AppearancePreferences[K]; label: string }[]
  description?: string
}) {
  const prefs = useStore($appearance)
  return (
    <Field>
      <FieldLabel className="text-ui" id={`${name}-label`}>
        {label}
      </FieldLabel>
      <ToggleGroup
        variant="outline"
        aria-labelledby={`${name}-label`}
        value={[prefs[name]]}
        className="flex-wrap"
        onValueChange={(values) => {
          if (values[0]) setAppearance({ ...prefs, [name]: values[0] })
        }}
      >
        {options.map((option) => (
          <ToggleGroupItem key={option.value} value={option.value}>
            {option.label}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      {description && (
        <FieldDescription className="text-ui">{description}</FieldDescription>
      )}
    </Field>
  )
}

export function AppearanceSettings() {
  const { t } = useTranslation()
  const appearancePrefs = useStore($appearance)
  const terminalPrefs = useStore($terminalAppearance)
  const [fontSizeDraft, setFontSizeDraft] = useState<string | null>(null)
  const fontSize = fontSizeDraft ?? String(terminalPrefs.fontSize)
  const isDocumentDark =
    appearancePrefs.mode === "dark" ||
    (appearancePrefs.mode === "system" &&
      typeof window !== "undefined" &&
      window.matchMedia("(prefers-color-scheme: dark)").matches)
  const previewTheme = resolveTerminalTheme(terminalPrefs.theme, {
    background: "var(--background)",
    foreground: "var(--foreground)",
    selectionBackground: "var(--muted)",
    isDark: isDocumentDark,
  })
  const themeOptions = terminalThemes.map((value) => ({
    value,
    label: t(terminalThemeLabelKeys[value]),
  }))
  useEffect(
    () =>
      $terminalAppearance.listen((prefs, previous) => {
        if (prefs.fontSize !== previous?.fontSize) setFontSizeDraft(null)
      }),
    []
  )
  const invalidFontSize =
    !fontSize || !Number.isFinite(Number(fontSize)) || Number(fontSize) <= 0
  const fontOptions = fonts.map((font) => ({
    ...font,
    label: font.value === "system" ? t("appearance.font.system") : font.label,
  }))
  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle className="text-section">
            {t("appearance.preferences")}
          </CardTitle>
          <CardDescription className="text-ui">
            {t("appearance.description")}
          </CardDescription>
        </CardHeader>
        <CardContent className="text-body">
          <FieldGroup className="gap-4">
            <PreferenceField
              name="mode"
              label={t("appearance.mode.label")}
              options={[
                { value: "system", label: t("appearance.mode.system") },
                { value: "light", label: t("appearance.mode.light") },
                { value: "dark", label: t("appearance.mode.dark") },
              ]}
            />
            <PreferenceField
              name="theme"
              label={t("appearance.theme.label")}
              options={[
                { value: "stone", label: t("appearance.theme.stone") },
                { value: "blue", label: t("appearance.theme.blue") },
              ]}
            />
            <PreferenceField
              name="bodyFont"
              label={t("appearance.font.body")}
              options={fontOptions}
            />
            <PreferenceField
              name="headingFont"
              label={t("appearance.font.heading")}
              options={fontOptions}
            />
            <PreferenceField
              name="radius"
              label={t("appearance.radius.label")}
              options={[
                { value: "default", label: t("appearance.radius.default") },
                { value: "small", label: t("appearance.radius.small") },
                { value: "large", label: t("appearance.radius.large") },
              ]}
              description={t("appearance.radius.description")}
            />
            <Card aria-label={t("appearance.preview.label")}>
              <CardHeader>
                <CardTitle className="text-section">FRP Panel</CardTitle>
                <CardDescription className="text-ui">
                  {t("appearance.preview.description")}
                </CardDescription>
              </CardHeader>
              <CardContent className="text-body">
                <Dialog>
                  <DialogTrigger render={<Button className="self-start" />}>
                    {t("appearance.preview.action")}
                  </DialogTrigger>
                  <DialogContent className="text-body">
                    <DialogHeader>
                      <DialogTitle className="text-section">
                        {t("appearance.preview.title")}
                      </DialogTitle>
                      <DialogDescription className="text-ui">
                        {t("appearance.preview.dialogDescription")}
                      </DialogDescription>
                    </DialogHeader>
                    <p className="text-body">
                      FRP Panel · Agent / FRPClient / FRPServer
                    </p>
                  </DialogContent>
                </Dialog>
              </CardContent>
            </Card>
          </FieldGroup>
        </CardContent>
        <CardFooter>
          <Button
            variant="outline"
            onClick={() => setAppearance(defaultAppearance)}
          >
            {t("common.actions.reset")}
          </Button>
        </CardFooter>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle className="text-section">
            {t("appearance.terminal.title")}
          </CardTitle>
          <CardDescription className="text-ui">
            {t("appearance.terminal.description")}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <FieldGroup className="grid items-start gap-4 md:grid-cols-2 lg:grid-cols-4">
            {(
              [
                {
                  name: "theme",
                  options: themeOptions,
                },
                {
                  name: "font",
                  options: [
                    { value: "jetbrains-mono", label: "JetBrains Mono" },
                    {
                      value: "system",
                      label: t("appearance.terminal.systemFont"),
                    },
                  ],
                },
                {
                  name: "fontSize",
                },
                {
                  name: "lineHeight",
                  options: terminalLineHeights.map((value) => ({
                    value: String(value),
                    label: `${value}×`,
                  })),
                },
              ] as const
            ).map((field) => (
              <Field
                key={field.name}
                data-invalid={field.name === "fontSize" && invalidFontSize}
              >
                <FieldLabel
                  className="text-ui"
                  htmlFor={`terminal-${field.name}`}
                >
                  {t(`appearance.terminal.${field.name}`)}
                  {field.name === "fontSize" && " (px)"}
                </FieldLabel>
                {field.name === "fontSize" ? (
                  <>
                    <Input
                      id="terminal-fontSize"
                      type="number"
                      inputMode="decimal"
                      step="any"
                      required
                      value={fontSize}
                      aria-invalid={invalidFontSize}
                      aria-describedby={
                        invalidFontSize ? "terminal-fontSize-error" : undefined
                      }
                      onChange={(event) => {
                        const value = event.currentTarget.value
                        const size = event.currentTarget.valueAsNumber
                        const valid = Number.isFinite(size) && size > 0
                        if (valid)
                          setTerminalAppearance({
                            ...terminalPrefs,
                            fontSize: size,
                          })
                        setFontSizeDraft(value)
                      }}
                    />
                    {invalidFontSize && (
                      <FieldError
                        id="terminal-fontSize-error"
                        className="text-ui"
                      >
                        {t("appearance.terminal.fontSizeInvalid")}
                      </FieldError>
                    )}
                  </>
                ) : (
                  <Select
                    value={String(terminalPrefs[field.name])}
                    items={field.options}
                    onValueChange={(value) => {
                      if (value)
                        setTerminalAppearance({
                          ...terminalPrefs,
                          [field.name]:
                            field.name === "lineHeight"
                              ? Number(value)
                              : field.name === "theme"
                                ? (value as TerminalThemeId)
                                : value,
                        })
                    }}
                  >
                    <SelectTrigger
                      id={`terminal-${field.name}`}
                      className="w-full"
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {field.options.map((option) => (
                        <SelectItem key={option.value} value={option.value}>
                          {field.name === "theme" ? (
                            <span className="inline-flex items-center gap-2">
                              <span
                                aria-hidden="true"
                                className="inline-flex size-3.5 shrink-0 items-center justify-center border border-border/80"
                                style={{
                                  backgroundColor: terminalThemeSwatches(
                                    option.value as TerminalThemeId,
                                    isDocumentDark
                                  ).background,
                                }}
                              >
                                <span
                                  className="size-1.5 rounded-full"
                                  style={{
                                    backgroundColor: terminalThemeSwatches(
                                      option.value as TerminalThemeId,
                                      isDocumentDark
                                    ).accent,
                                  }}
                                />
                              </span>
                              <span>{option.label}</span>
                            </span>
                          ) : (
                            option.label
                          )}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              </Field>
            ))}
          </FieldGroup>
          <div
            aria-label={t("appearance.preview.label")}
            className="mt-4 overflow-x-auto border p-3 font-mono whitespace-pre"
            style={{
              backgroundColor: previewTheme.background,
              color: previewTheme.foreground,
              fontFamily: terminalFonts[terminalPrefs.font],
              fontSize: `${terminalPrefs.fontSize}px`,
              lineHeight: terminalPrefs.lineHeight,
            }}
          >
            <div>
              <span>{"PS D:\\frpp> "}</span>
              <span style={{ color: previewTheme.brightYellow }}>
                Get-Service
              </span>
              <span style={{ color: previewTheme.cyan }}>{" -Name frpp*"}</span>
            </div>
            <div>
              <span style={{ color: previewTheme.brightGreen }}>root@node</span>
              <span>:</span>
              <span style={{ color: previewTheme.brightBlue }}>~/frp-panel</span>
              <span>{"# ls -la"}</span>
            </div>
          </div>
        </CardContent>
        <CardFooter>
          <Button
            variant="outline"
            onClick={() => {
              setTerminalAppearance(defaultTerminalAppearance)
              setFontSizeDraft(null)
            }}
          >
            {t("common.actions.reset")}
          </Button>
        </CardFooter>
      </Card>
    </>
  )
}
