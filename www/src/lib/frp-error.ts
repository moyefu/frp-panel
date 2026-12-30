import type { TFunction } from "i18next"

const CUSTOM_DOMAIN_IN_SUBDOMAIN_HOST =
  /^custom domain \[([^\]]+)\] should not belong to subdomain host \[([^\]]+)\]$/i
const PROXY_ALREADY_EXISTS = /^proxy \[([^\]]+)\] already exists$/i

export function formatRuntimeFailure(message: string, t: TFunction): string {
  const trimmed = message.trim()
  if (!trimmed) return message

  const domainMatch = CUSTOM_DOMAIN_IN_SUBDOMAIN_HOST.exec(trimmed)
  if (domainMatch) {
    return t("frp.errors.customDomainInSubdomainHost", {
      domain: domainMatch[1],
      host: domainMatch[2],
    })
  }

  const existsMatch = PROXY_ALREADY_EXISTS.exec(trimmed)
  if (existsMatch) {
    return t("frp.errors.proxyAlreadyExists", {
      name: existsMatch[1],
    })
  }

  switch (trimmed.toLowerCase()) {
    case "group params invalid":
      return t("frp.errors.groupParamsInvalid")
    case "group auth failed":
      return t("frp.errors.groupAuthFailed")
    case "group should have same remote port":
      return t("frp.errors.groupDifferentPort")
    case "port already used":
      return t("frp.errors.portAlreadyUsed")
    case "port not allowed":
      return t("frp.errors.portNotAllowed")
    case "subdomain is not allowed":
      return t("frp.errors.subdomainNotAllowed")
    case "custom domains are not allowed":
      return t("frp.errors.customDomainsNotAllowed")
    case "vhost http port is not set":
      return t("frp.errors.vhostHttpPortNotSet")
    case "vhost https port is not set":
      return t("frp.errors.vhostHttpsPortNotSet")
    default:
      return message
  }
}
