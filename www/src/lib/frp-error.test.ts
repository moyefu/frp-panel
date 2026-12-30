import assert from "node:assert/strict"
import test from "node:test"
import type { TFunction } from "i18next"
import { formatRuntimeFailure } from "./frp-error"

const t = ((key: string, values?: Record<string, unknown>) =>
  values ? `${key}:${JSON.stringify(values)}` : key) as unknown as TFunction

test("formatRuntimeFailure translates known fatedier/frp runtime errors", () => {
  assert.equal(
    formatRuntimeFailure(
      "custom domain [kali-ping.moyefu1.ccwu.cc] should not belong to subdomain host [moyefu1.ccwu.cc]",
      t
    ),
    'frp.errors.customDomainInSubdomainHost:{"domain":"kali-ping.moyefu1.ccwu.cc","host":"moyefu1.ccwu.cc"}'
  )
  assert.equal(
    formatRuntimeFailure("proxy [web-http] already exists", t),
    'frp.errors.proxyAlreadyExists:{"name":"web-http"}'
  )
  assert.equal(
    formatRuntimeFailure("group params invalid", t),
    "frp.errors.groupParamsInvalid"
  )
  assert.equal(
    formatRuntimeFailure("group auth failed", t),
    "frp.errors.groupAuthFailed"
  )
  assert.equal(
    formatRuntimeFailure("group should have same remote port", t),
    "frp.errors.groupDifferentPort"
  )
  assert.equal(
    formatRuntimeFailure("port already used", t),
    "frp.errors.portAlreadyUsed"
  )
  assert.equal(
    formatRuntimeFailure("port not allowed", t),
    "frp.errors.portNotAllowed"
  )
  assert.equal(
    formatRuntimeFailure("subdomain is not allowed", t),
    "frp.errors.subdomainNotAllowed"
  )
  assert.equal(
    formatRuntimeFailure("custom domains are not allowed", t),
    "frp.errors.customDomainsNotAllowed"
  )
  assert.equal(
    formatRuntimeFailure("vhost http port is not set", t),
    "frp.errors.vhostHttpPortNotSet"
  )
  assert.equal(
    formatRuntimeFailure("vhost https port is not set", t),
    "frp.errors.vhostHttpsPortNotSet"
  )
})

test("formatRuntimeFailure preserves unrecognized errors unchanged", () => {
  const raw = "some unexpected backend error"
  assert.equal(formatRuntimeFailure(raw, t), raw)
})
