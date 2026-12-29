import type { TokenType } from "@/lib/api/token"

export const tokenModuleLabels = {
  platform: "tokens.modules.platform.name",
  system: "tokens.modules.system.name",
  agent: "tokens.modules.agent.name",
  agent_log: "tokens.modules.agentLog.name",
  agent_pty: "tokens.modules.agentPty.name",
  agent_tunnel: "tokens.modules.agentTunnel.name",
  frp_server: "tokens.modules.frpServer.name",
  frp_client: "tokens.modules.frpClient.name",
  frp_proxy: "tokens.modules.frpProxy.name",
  frp_visitor: "tokens.modules.frpVisitor.name",
  worker: "tokens.modules.worker.name",
  wireguard: "tokens.modules.wireguard.name",
} as const

export const tokenModuleDescriptions = {
  platform: "tokens.modules.platform.description",
  system: "tokens.modules.system.description",
  agent: "tokens.modules.agent.description",
  agent_log: "tokens.modules.agentLog.description",
  agent_pty: "tokens.modules.agentPty.description",
  agent_tunnel: "tokens.modules.agentTunnel.description",
  frp_server: "tokens.modules.frpServer.description",
  frp_client: "tokens.modules.frpClient.description",
  frp_proxy: "tokens.modules.frpProxy.description",
  frp_visitor: "tokens.modules.frpVisitor.description",
  worker: "tokens.modules.worker.description",
  wireguard: "tokens.modules.wireguard.description",
} as const

export const tokenTypeLabels = {
  api: "tokens.tabs.api",
  join: "tokens.tabs.join",
  mcp: "tokens.tabs.mcp",
} as const satisfies Record<TokenType, string>

export const tokenTypeDescriptions = {
  api: "tokens.descriptions.api",
  join: "tokens.descriptions.join",
  mcp: "tokens.descriptions.mcp",
} as const satisfies Record<TokenType, string>

export type TokenModuleLabelKey =
  (typeof tokenModuleLabels)[keyof typeof tokenModuleLabels]
export type TokenModuleDescriptionKey =
  (typeof tokenModuleDescriptions)[keyof typeof tokenModuleDescriptions]

export function getModuleLabelKey(id: string): TokenModuleLabelKey | undefined {
  return tokenModuleLabels[id as keyof typeof tokenModuleLabels]
}

export function getModuleDescriptionKey(
  id: string
): TokenModuleDescriptionKey | undefined {
  return tokenModuleDescriptions[id as keyof typeof tokenModuleDescriptions]
}

export function buildMCPConfigSnippet(tokenValue: string): string {
  const endpoint = `${window.location.origin}/mcp`
  return JSON.stringify(
    {
      mcpServers: {
        "frp-panel": {
          url: endpoint,
          headers: {
            Authorization: `Bearer ${tokenValue}`,
          },
        },
      },
    },
    null,
    2
  )
}

export function buildAPISnippet(tokenValue: string): string {
  const endpoint = `${window.location.origin}/api/v2/platform/overview`
  return `curl -H "Authorization: Bearer ${tokenValue}" "${endpoint}"`
}

export function buildJoinSnippet(tokenValue: string): string {
  return `Authorization: Bearer ${tokenValue}\nPOST ${window.location.origin}/api/v2/agent/create`
}
