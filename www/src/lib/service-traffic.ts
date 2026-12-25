import { decodeConfigJson } from "./api/frp/config"
import type { FRPTrafficSample } from "./pb/types_frp"
import { runtimeBytes } from "./wireguard-runtime"

export type ServiceTrafficWindow = {
  startDay: string
  endDay: string
  today: string
  daysList: string[]
}

export type ServiceTrafficSummary = {
  todayIn: bigint
  todayOut: bigint
  totalIn: bigint
  totalOut: bigint
  hasData: boolean
}

export type ServiceTrafficDay = {
  day: string
  inBytes: bigint
  outBytes: bigint
  reported: boolean
}

export type ServiceDailyTraffic = {
  days: ServiceTrafficDay[]
  totalIn: bigint
  totalOut: bigint
  todayIn: bigint
  todayOut: bigint
  hasData: boolean
}

function formatLocalDay(date: Date): string {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, "0")
  const day = String(date.getDate()).padStart(2, "0")
  return `${year}-${month}-${day}`
}

/**
 * 构建本地时区的统计日期窗口。
 * endDay 取明天，避免浏览器与服务端时区差异导致当天样本被截断。
 */
export function trafficDateWindow(
  days: 7 | 30,
  now = new Date()
): ServiceTrafficWindow {
  const base = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const daysList: string[] = []
  for (let offset = days - 1; offset >= 0; offset--) {
    daysList.push(
      formatLocalDay(
        new Date(base.getFullYear(), base.getMonth(), base.getDate() - offset)
      )
    )
  }
  const endDay = formatLocalDay(
    new Date(base.getFullYear(), base.getMonth(), base.getDate() + 1)
  )
  return {
    startDay: daysList[0],
    endDay,
    today: daysList[daysList.length - 1],
    daysList,
  }
}

/**
 * 与 FRPC 运行时上报名称保持一致：连接器配置了 user 时代理名为 `${user}.${name}`。
 */
export function resolveFullProxyName(
  proxyName: string,
  commonConfigJson?: Uint8Array
): string {
  if (!commonConfigJson?.length) return proxyName
  try {
    const common = decodeConfigJson(commonConfigJson) as { user?: unknown }
    if (typeof common?.user === "string" && common.user.trim()) {
      return `${common.user}.${proxyName}`
    }
  } catch {
    /* 原文解析失败时回退到未加前缀的代理名。 */
  }
  return proxyName
}

export function summarizeServiceTraffic(
  samples: readonly FRPTrafficSample[] | undefined,
  today: string,
  proxyName?: string,
  proxyType?: string
): ServiceTrafficSummary {
  let todayIn = 0n
  let todayOut = 0n
  let totalIn = 0n
  let totalOut = 0n
  let hasData = false
  if (!samples?.length) {
    return { todayIn, todayOut, totalIn, totalOut, hasData }
  }
  const expectedType = proxyType?.toLowerCase()
  for (const sample of samples) {
    if (proxyName !== undefined && sample.proxyName !== proxyName) continue
    if (
      expectedType !== undefined &&
      sample.proxyType.toLowerCase() !== expectedType
    )
      continue
    hasData = true
    totalIn += sample.trafficIn
    totalOut += sample.trafficOut
    if (sample.day === today) {
      todayIn += sample.trafficIn
      todayOut += sample.trafficOut
    }
  }
  return { todayIn, todayOut, totalIn, totalOut, hasData }
}

export function buildServiceDailyTraffic(
  samples: readonly FRPTrafficSample[] | undefined,
  daysList: readonly string[]
): ServiceDailyTraffic {
  const buckets = new Map<
    string,
    { inBytes: bigint; outBytes: bigint; reported: boolean }
  >()
  for (const day of daysList) {
    buckets.set(day, { inBytes: 0n, outBytes: 0n, reported: false })
  }
  let hasData = false
  if (samples?.length) {
    for (const sample of samples) {
      const bucket = buckets.get(sample.day)
      if (!bucket) continue
      hasData = true
      bucket.inBytes += sample.trafficIn
      bucket.outBytes += sample.trafficOut
      bucket.reported = true
    }
  }
  const days: ServiceTrafficDay[] = daysList.map((day) => {
    const bucket = buckets.get(day)!
    return { day, ...bucket }
  })
  let totalIn = 0n
  let totalOut = 0n
  for (const day of days) {
    totalIn += day.inBytes
    totalOut += day.outBytes
  }
  const today = days[days.length - 1]
  return {
    days,
    totalIn,
    totalOut,
    todayIn: today?.inBytes ?? 0n,
    todayOut: today?.outBytes ?? 0n,
    hasData,
  }
}

/** 格式化流量并去掉整数后多余的小数位，与平台总览保持一致。 */
export function formatTrafficBytes(value: bigint): string {
  return runtimeBytes(value).replace(/\.00 /, " ")
}
