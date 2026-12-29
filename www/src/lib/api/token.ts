import { requestJSON } from "./request"
import type { RequestOptions } from "./request"

export type TokenType = "api" | "join" | "mcp"

export interface TokenPermissionRule {
  method: string
  path: string
}

export interface TokenPermissionModule {
  id: string
  read_scope?: string
  write_scope?: string
  admin_only?: boolean
  dangerous?: boolean
  api_only?: boolean
  read_routes?: TokenPermissionRule[]
  write_routes?: TokenPermissionRule[]
}

export interface TokenInfo {
  id: string
  type: TokenType
  name: string
  remark: string
  token_prefix: string
  scopes: string[]
  permissions: TokenPermissionRule[]
  created_at_ms: number
  updated_at_ms?: number
  expires_at_ms?: number
  revoked_at_ms?: number
  last_used_at_ms?: number
}

export interface ListTokensResponse {
  tokens: TokenInfo[]
  catalog: {
    api_modules: TokenPermissionModule[]
    mcp_modules: TokenPermissionModule[]
  }
}

export interface CreateTokenInput {
  type: TokenType
  name: string
  remark?: string
  scopes?: string[]
  expires_at_ms?: number
}

export interface CreateTokenResponse {
  token: string
  info: TokenInfo
}

export interface UpdateTokenInput {
  id: string
  name: string
  remark?: string
  scopes: string[]
  expires_at_ms?: number
  clear_expires_at?: boolean
}

export interface UpdateTokenResponse {
  info: TokenInfo
}

export function listTokens(
  type?: TokenType,
  options?: RequestOptions
): Promise<ListTokensResponse> {
  return requestJSON<ListTokensResponse>(
    "/api/v2/user/tokens/list",
    "POST",
    type ? { type } : {},
    options
  )
}

export function createToken(
  input: CreateTokenInput,
  options?: RequestOptions
): Promise<CreateTokenResponse> {
  return requestJSON<CreateTokenResponse>(
    "/api/v2/user/tokens/create",
    "POST",
    input,
    options
  )
}

export function updateToken(
  input: UpdateTokenInput,
  options?: RequestOptions
): Promise<UpdateTokenResponse> {
  return requestJSON<UpdateTokenResponse>(
    "/api/v2/user/tokens/update",
    "POST",
    input,
    options
  )
}

export function revokeToken(
  id: string,
  options?: RequestOptions
): Promise<{ ok: boolean }> {
  return requestJSON<{ ok: boolean }>(
    "/api/v2/user/tokens/revoke",
    "POST",
    { id },
    options
  )
}

export function restoreToken(
  id: string,
  options?: RequestOptions
): Promise<{ ok: boolean }> {
  return requestJSON<{ ok: boolean }>(
    "/api/v2/user/tokens/restore",
    "POST",
    { id },
    options
  )
}

export function deleteToken(
  id: string,
  options?: RequestOptions
): Promise<{ ok: boolean }> {
  return requestJSON<{ ok: boolean }>(
    "/api/v2/user/tokens/delete",
    "POST",
    { id },
    options
  )
}
