import type { TFunction } from "i18next"

const OPENWRT_FW4_ZONE_WARNING =
  /^openwrt fw4 detected: interface ([^\s]+) is not assigned to any firewall zone/i
const SYSCTL_WRITE_FAILED = /^write ([^:]+): (.+)$/i
const DIAGNOSE_PERMISSION_DENIED = /socket:\s*permission denied/i
const DIAGNOSE_TIMED_OUT = /^diagnose timed out after (.+)$/i
const DIAGNOSE_INTERFACE_NOT_RUNNING =
  /^wireguard (\d+) is not running on this agent$/i

export function formatWireGuardRelayReason(
  reason: string,
  t: TFunction
): string {
  const trimmed = reason.trim()
  if (!trimmed) return reason

  const lower = trimmed.toLowerCase()
  if (lower === "windows: relay/forwarding not supported in phase 1") {
    return t("wg.errors.relayWindowsUnsupported")
  }
  if (lower === "unsupported platform") {
    return t("wg.errors.relayUnsupportedPlatform")
  }

  const fw4Match = OPENWRT_FW4_ZONE_WARNING.exec(trimmed)
  if (fw4Match) {
    return t("wg.errors.relayOpenWrtFw4Zone", { iface: fw4Match[1] })
  }

  const writeMatch = SYSCTL_WRITE_FAILED.exec(trimmed)
  if (writeMatch) {
    return t("wg.errors.relaySysctlWriteFailed", {
      path: writeMatch[1],
      detail: writeMatch[2],
    })
  }

  return reason
}

export function formatWireGuardDiagnoseError(
  message: string,
  t: TFunction
): string {
  const trimmed = message.trim()
  if (!trimmed) return message

  if (DIAGNOSE_PERMISSION_DENIED.test(trimmed)) {
    return t("wg.errors.diagnosePermissionDenied")
  }

  const lower = trimmed.toLowerCase()
  if (lower === "no icmp reply") {
    return t("wg.errors.diagnoseNoIcmpReply")
  }
  if (lower === "target is not covered by any peer allowed ips") {
    return t("wg.errors.diagnoseTargetNotRouted")
  }
  if (lower === "port is required for kind=port") {
    return t("wg.errors.diagnosePortRequired")
  }

  const timeoutMatch = DIAGNOSE_TIMED_OUT.exec(trimmed)
  if (timeoutMatch) {
    return t("wg.errors.diagnoseTimedOut", { duration: timeoutMatch[1] })
  }

  const notRunningMatch = DIAGNOSE_INTERFACE_NOT_RUNNING.exec(trimmed)
  if (notRunningMatch) {
    return t("wg.errors.diagnoseInterfaceNotRunning", {
      id: notRunningMatch[1],
    })
  }

  return message
}
