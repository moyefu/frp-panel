import { useMemo, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"
import { ArrowDownLeftIcon, ArrowUpRightIcon, ClockIcon } from "lucide-react"
import { entityIcons } from "@/lib/entity-icons"
import { serviceTrafficOptions } from "@/lib/query/frp"
import {
  buildServiceDailyTraffic,
  formatTrafficBytes,
  trafficDateWindow,
} from "@/lib/service-traffic"
import { OverviewSection } from "@/components/base/detail-overview"
import { RequestError } from "@/components/base/request-error"
import { Button } from "@/components/ui/button"

const inboundBar = "bg-[var(--info)]"
const outboundBar = "bg-foreground"

export function ServiceTraffic({
  serverId,
  clientId,
  proxyId,
  active,
}: {
  serverId: string
  clientId: string
  proxyId: string
  active: boolean
}) {
  const { t, i18n } = useTranslation()
  const [range, setRange] = useState<7 | 30>(7)
  const [selected, setSelected] = useState<string>()
  const [hovered, setHovered] = useState<string>()

  const window = useMemo(() => trafficDateWindow(range), [range])
  const traffic = useQuery(
    serviceTrafficOptions(
      serverId,
      clientId,
      proxyId,
      window.startDay,
      window.endDay,
      active && !!serverId
    )
  )

  const series = useMemo(
    () => buildServiceDailyTraffic(traffic.data?.samples, window.daysList),
    [traffic.data?.samples, window.daysList]
  )

  const rangeToggle = (
    <div className="inline-flex items-center gap-1">
      {([7, 30] as const).map((days) => (
        <Button
          key={days}
          type="button"
          size="sm"
          variant={range === days ? "default" : "outline"}
          aria-pressed={range === days}
          onClick={() => {
            setRange(days)
            setSelected(undefined)
            setHovered(undefined)
          }}
        >
          {t(
            days === 7 ? "service.traffic.range7d" : "service.traffic.range30d"
          )}
        </Button>
      ))}
    </div>
  )

  if (!serverId) {
    return (
      <OverviewSection title={t("service.traffic.title")}>
        <p className="text-ui color-muted">
          {t("service.traffic.externalUnsupported")}
        </p>
      </OverviewSection>
    )
  }

  const total = series.totalIn + series.totalOut
  const todayTotal = series.todayIn + series.todayOut
  const days = series.days
  const peak = Math.max(
    1,
    ...days.map((day) => Number(day.inBytes + day.outBytes))
  )
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"]
  const unit = Math.min(units.length - 1, Math.floor(Math.log2(peak) / 10))
  const rawStep = Math.max(unit === 0 ? 1 : 0, peak / 1024 ** unit / 4)
  const magnitude = 10 ** Math.floor(Math.log10(rawStep))
  const step =
    ([1, 2, 2.5, 5, 10].find((n) => n * magnitude >= rawStep) ?? 10) * magnitude
  const axisMax = 4 * step * 1024 ** unit
  const activeDay =
    days.find((day) => day.day === (hovered ?? selected)) ??
    days[days.length - 1]
  const tickFormat = new Intl.NumberFormat(i18n.language, {
    maximumFractionDigits: 2,
  })
  const dateFormat = new Intl.DateTimeFormat(i18n.language, {
    month: "numeric",
    day: "numeric",
    timeZone: "UTC",
  })

  return (
    <OverviewSection title={t("service.traffic.title")} actions={rangeToggle}>
      {traffic.error ? (
        <RequestError
          error={traffic.error}
          onRetry={() => {
            void traffic.refetch()
          }}
        />
      ) : traffic.isPending ? (
        <p className="text-ui color-muted">{t("common.loading")}</p>
      ) : !series.hasData ? (
        <p className="text-ui color-muted">{t("service.traffic.empty")}</p>
      ) : (
        <div className="flex min-w-0 flex-col gap-4">
          <dl className="flex min-w-0 flex-wrap items-center gap-x-5 gap-y-2 text-table tabular-nums">
            <div className="inline-flex items-center gap-2">
              <dt className="inline-flex items-center gap-1 color-muted">
                <entityIcons.traffic aria-hidden className="size-4" />
                {t("service.traffic.total")}
              </dt>
              <dd>{formatTrafficBytes(total)}</dd>
            </div>
            <div className="inline-flex items-center gap-2">
              <dt className="inline-flex items-center gap-1 color-muted">
                <ArrowDownLeftIcon aria-hidden className="size-4" />
                {t("service.traffic.inbound")}
              </dt>
              <dd>{formatTrafficBytes(series.totalIn)}</dd>
            </div>
            <div className="inline-flex items-center gap-2">
              <dt className="inline-flex items-center gap-1 color-muted">
                <ArrowUpRightIcon aria-hidden className="size-4" />
                {t("service.traffic.outbound")}
              </dt>
              <dd>{formatTrafficBytes(series.totalOut)}</dd>
            </div>
            <div className="inline-flex items-center gap-2">
              <dt className="inline-flex items-center gap-1 color-muted">
                <ClockIcon aria-hidden className="size-4" />
                {t("service.traffic.today")}
              </dt>
              <dd>{formatTrafficBytes(todayTotal)}</dd>
            </div>
          </dl>

          <section className="min-w-0">
            <h3 className="text-section">
              {t("service.traffic.daily")}{" "}
              <span className="text-ui color-muted">· {units[unit]}</span>
            </h3>
            <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-ui tabular-nums">
              {days.length === 30 ? (
                <select
                  className="h-8 border bg-background px-2 focus-visible:outline-ring"
                  aria-label={t("platform.overview.day")}
                  value={activeDay.day}
                  onChange={(event) => {
                    setHovered(undefined)
                    setSelected(event.target.value)
                  }}
                >
                  {days.map((day) => (
                    <option key={day.day} value={day.day}>
                      {day.day}
                    </option>
                  ))}
                </select>
              ) : (
                <time className="color-muted">{activeDay.day}</time>
              )}
              <span className="inline-flex items-center gap-1">
                <i className={`size-2 ${inboundBar}`} aria-hidden />
                {t("service.traffic.inbound")}
                {activeDay.reported && (
                  <span>{formatTrafficBytes(activeDay.inBytes)}</span>
                )}
              </span>
              <span className="inline-flex items-center gap-1">
                <i className={`size-2 ${outboundBar}`} aria-hidden />
                {t("service.traffic.outbound")}
                {activeDay.reported && (
                  <span>{formatTrafficBytes(activeDay.outBytes)}</span>
                )}
              </span>
              <span className="color-muted">
                {activeDay.reported
                  ? `${t("service.traffic.total")} ${formatTrafficBytes(activeDay.inBytes + activeDay.outBytes)}`
                  : t("platform.overview.missing")}
              </span>
            </div>

            <div className="mt-4 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3">
              <div
                aria-hidden
                className="relative text-right text-ui color-muted tabular-nums"
              >
                <span className="invisible">{tickFormat.format(step * 4)}</span>
                {[4, 3, 2, 1, 0].map((n) => (
                  <span
                    className="absolute right-0 -translate-y-1/2"
                    key={n}
                    style={{ top: `${(4 - n) * 25}%` }}
                  >
                    {tickFormat.format(step * n)}
                  </span>
                ))}
              </div>
              <div
                className="relative flex h-36 sm:h-40"
                onPointerLeave={() => setHovered(undefined)}
              >
                {[0, 1, 2, 3, 4].map((n) => (
                  <div
                    aria-hidden
                    key={n}
                    className="pointer-events-none absolute inset-x-0 border-t"
                    style={{ top: `${n * 25}%` }}
                  />
                ))}
                {days.map((day) => {
                  const dayTotal = day.inBytes + day.outBytes
                  return (
                    <button
                      type="button"
                      key={day.day}
                      aria-pressed={activeDay.day === day.day}
                      aria-label={
                        day.reported
                          ? `${day.day}, ${t("service.traffic.inbound")} ${formatTrafficBytes(day.inBytes)}, ${t("service.traffic.outbound")} ${formatTrafficBytes(day.outBytes)}, ${t("service.traffic.total")} ${formatTrafficBytes(dayTotal)}`
                          : `${day.day}, ${t("platform.overview.missing")}`
                      }
                      className="relative flex min-w-0 flex-1 touch-pan-y flex-col items-center justify-end hover:bg-muted/50 focus-visible:z-10 focus-visible:outline-2 focus-visible:outline-ring aria-pressed:bg-muted/50"
                      onPointerEnter={(event) => {
                        if (event.pointerType === "mouse") setHovered(day.day)
                      }}
                      onFocus={() => {
                        setHovered(undefined)
                        setSelected(day.day)
                      }}
                      onClick={() => setSelected(day.day)}
                    >
                      {day.reported && (
                        <>
                          <span
                            className={`w-3/5 max-w-12 ${outboundBar}`}
                            style={{
                              height: `${(Number(day.outBytes) / axisMax) * 100}%`,
                            }}
                          />
                          <span
                            className={`w-3/5 max-w-12 ${inboundBar}`}
                            style={{
                              height:
                                dayTotal === 0n
                                  ? 2
                                  : `${(Number(day.inBytes) / axisMax) * 100}%`,
                            }}
                          />
                        </>
                      )}
                    </button>
                  )
                })}
              </div>
              <div
                aria-hidden
                className="col-start-2 mt-2 grid text-center text-ui color-muted tabular-nums"
                style={{
                  gridTemplateColumns: `repeat(${days.length}, minmax(0, 1fr))`,
                }}
              >
                {days.map((day, index) => {
                  const edge = index === 0 || index === days.length - 1
                  if (!edge && index !== Math.floor(days.length / 2))
                    return null
                  return (
                    <span
                      key={day.day}
                      className={
                        edge && days.length === 30
                          ? index === 0
                            ? "justify-self-start"
                            : "justify-self-end"
                          : "justify-self-center"
                      }
                      style={{ gridColumn: index + 1 }}
                    >
                      {dateFormat.format(new Date(day.day))}
                    </span>
                  )
                })}
              </div>
            </div>
          </section>
        </div>
      )}
    </OverviewSection>
  )
}
