export const DEFAULT_WINDOWS_WIREGUARD_VERSION = "0.5.3"
export const WINDOWS_TUNNEL_NAME_RE = /^[a-zA-Z0-9_=+.-]{1,32}$/

export function isValidWindowsTunnelName(name: string): boolean {
  return WINDOWS_TUNNEL_NAME_RE.test(name.trim())
}

export function defaultWindowsWireGuardMsiUrl(arch?: string): string {
  switch (arch?.trim().toLowerCase()) {
    case "arm64":
    case "aarch64":
      return `https://download.wireguard.com/windows-client/wireguard-arm64-${DEFAULT_WINDOWS_WIREGUARD_VERSION}.msi`
    case "386":
    case "x86":
      return `https://download.wireguard.com/windows-client/wireguard-x86-${DEFAULT_WINDOWS_WIREGUARD_VERSION}.msi`
    default:
      return `https://download.wireguard.com/windows-client/wireguard-amd64-${DEFAULT_WINDOWS_WIREGUARD_VERSION}.msi`
  }
}
