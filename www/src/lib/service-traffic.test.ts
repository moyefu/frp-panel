import assert from "node:assert/strict"
import { test } from "node:test"
import { encodeConfigJson } from "./api/frp/config"
import { FRPTrafficSample } from "./pb/types_frp"
import {
  buildServiceDailyTraffic,
  formatTrafficBytes,
  resolveFullProxyName,
  summarizeServiceTraffic,
  trafficDateWindow,
} from "./service-traffic"

test("trafficDateWindow returns local day range ending at tomorrow", () => {
  const now = new Date(2026, 11, 25, 16, 30, 0)
  const w7 = trafficDateWindow(7, now)
  assert.equal(w7.today, "2026-12-25")
  assert.equal(w7.startDay, "2026-12-19")
  assert.equal(w7.endDay, "2026-12-26")
  assert.equal(w7.daysList.length, 7)
  assert.equal(w7.daysList[0], "2026-12-19")
  assert.equal(w7.daysList[6], "2026-12-25")

  const w30 = trafficDateWindow(30, now)
  assert.equal(w30.daysList.length, 30)
  assert.equal(w30.daysList[0], "2026-11-26")
  assert.equal(w30.today, "2026-12-25")
  assert.equal(w30.endDay, "2026-12-26")
})

test("resolveFullProxyName prefixes user when configured", () => {
  assert.equal(resolveFullProxyName("ssh"), "ssh")
  assert.equal(resolveFullProxyName("ssh", new Uint8Array()), "ssh")
  assert.equal(
    resolveFullProxyName("ssh", encodeConfigJson({ serverAddr: "1.2.3.4" })),
    "ssh"
  )
  assert.equal(
    resolveFullProxyName("ssh", encodeConfigJson({ user: "moyefu" })),
    "moyefu.ssh"
  )
  assert.equal(
    resolveFullProxyName("ssh", new TextEncoder().encode("{broken json")),
    "ssh"
  )
})

test("summarizeServiceTraffic filters by proxy name and type", () => {
  const samples = [
    FRPTrafficSample.create({
      proxyName: "moyefu.ssh",
      proxyType: "tcp",
      day: "2026-12-24",
      trafficIn: 100n,
      trafficOut: 200n,
    }),
    FRPTrafficSample.create({
      proxyName: "moyefu.ssh",
      proxyType: "tcp",
      day: "2026-12-25",
      trafficIn: 50n,
      trafficOut: 75n,
    }),
    FRPTrafficSample.create({
      proxyName: "moyefu.ssh",
      proxyType: "udp",
      day: "2026-12-25",
      trafficIn: 999n,
      trafficOut: 999n,
    }),
    FRPTrafficSample.create({
      proxyName: "other.ssh",
      proxyType: "tcp",
      day: "2026-12-25",
      trafficIn: 500n,
      trafficOut: 500n,
    }),
  ]

  assert.deepEqual(
    summarizeServiceTraffic(samples, "2026-12-25", "moyefu.ssh", "TCP"),
    {
      todayIn: 50n,
      todayOut: 75n,
      totalIn: 150n,
      totalOut: 275n,
      hasData: true,
    }
  )

  assert.deepEqual(
    summarizeServiceTraffic(samples, "2026-12-25", "missing", "tcp"),
    {
      todayIn: 0n,
      todayOut: 0n,
      totalIn: 0n,
      totalOut: 0n,
      hasData: false,
    }
  )
})

test("buildServiceDailyTraffic gap-fills missing days and aggregates totals", () => {
  const daysList = ["2026-12-23", "2026-12-24", "2026-12-25"]
  const samples = [
    FRPTrafficSample.create({
      proxyName: "web",
      proxyType: "http",
      day: "2026-12-23",
      trafficIn: 10n,
      trafficOut: 20n,
    }),
    FRPTrafficSample.create({
      proxyName: "web",
      proxyType: "http",
      day: "2026-12-25",
      trafficIn: 0n,
      trafficOut: 0n,
    }),
  ]

  const result = buildServiceDailyTraffic(samples, daysList)
  assert.equal(result.hasData, true)
  assert.equal(result.totalIn, 10n)
  assert.equal(result.totalOut, 20n)
  assert.equal(result.todayIn, 0n)
  assert.equal(result.todayOut, 0n)
  assert.deepEqual(result.days, [
    { day: "2026-12-23", inBytes: 10n, outBytes: 20n, reported: true },
    { day: "2026-12-24", inBytes: 0n, outBytes: 0n, reported: false },
    { day: "2026-12-25", inBytes: 0n, outBytes: 0n, reported: true },
  ])
})

test("formatTrafficBytes strips trailing .00 decimals", () => {
  assert.equal(formatTrafficBytes(0n), "0 B")
  assert.equal(formatTrafficBytes(1024n), "1 KiB")
  assert.equal(formatTrafficBytes(1536n), "1.50 KiB")
})
