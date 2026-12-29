import { queryOptions, type QueryClient } from "@tanstack/react-query"
import { listTokens } from "../api/token"

export const apiTokenOptions = queryOptions({
  queryKey: ["apiTokens"],
  queryFn: ({ signal }) => listTokens(undefined, { signal }),
})

// invalidateAPITokens refreshes the token list cache across settings and node join dialogs.
export function invalidateAPITokens(client: QueryClient) {
  return client.invalidateQueries({ queryKey: apiTokenOptions.queryKey })
}
