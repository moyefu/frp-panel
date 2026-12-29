package defs

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTokenPermissionValidation(t *testing.T) {
	// Join tokens ignore scopes.
	scopes, err := NormalizeAndValidateScopes(TokenTypeJoin, []string{"agent:read"}, false)
	require.NoError(t, err)
	require.Nil(t, scopes)

	// Empty scopes rejected for api and mcp.
	_, err = NormalizeAndValidateScopes(TokenTypeAPI, nil, false)
	require.Error(t, err)
	_, err = NormalizeAndValidateScopes(TokenTypeMCP, []string{"  "}, true)
	require.Error(t, err)

	// Non-admin cannot grant system scopes.
	_, err = NormalizeAndValidateScopes(TokenTypeAPI, []string{"system:read"}, false)
	require.ErrorContains(t, err, "admin")
	_, err = NormalizeAndValidateScopes(TokenTypeMCP, []string{"system:write"}, false)
	require.ErrorContains(t, err, "admin")

	// Admin can grant system scopes.
	scopes, err = NormalizeAndValidateScopes(TokenTypeMCP, []string{"wireguard:read", "system:read", "wireguard:read"}, true)
	require.NoError(t, err)
	require.Equal(t, []string{"system:read", "wireguard:read"}, scopes)

	// API-only scope rejected for MCP tokens, allowed for API tokens.
	_, err = NormalizeAndValidateScopes(TokenTypeMCP, []string{"agent_tunnel:write"}, true)
	require.ErrorContains(t, err, "API tokens")
	scopes, err = NormalizeAndValidateScopes(TokenTypeAPI, []string{"agent_tunnel:write"}, false)
	require.NoError(t, err)
	require.Equal(t, []string{"agent_tunnel:write"}, scopes)

	// Unknown scope rejected.
	_, err = NormalizeAndValidateScopes(TokenTypeAPI, []string{"user:write"}, true)
	require.ErrorContains(t, err, "unknown")

	// Catalog filtering.
	nonAdminMCP := TokenPermissionCatalog(TokenTypeMCP, false)
	for _, mod := range nonAdminMCP {
		require.False(t, mod.AdminOnly)
		require.False(t, mod.APIOnly)
	}
	adminAPI := TokenPermissionCatalog(TokenTypeAPI, true)
	require.Len(t, adminAPI, 12)
	require.Nil(t, TokenPermissionCatalog(TokenTypeJoin, true))
}

func TestPermissionsForScopes(t *testing.T) {
	perms := PermissionsForScopes([]string{"agent_log:read", "agent_pty:write", "system:write"}, false)
	require.Contains(t, perms, APIPermission{Method: http.MethodGet, Path: "^/api/v2/agent/[^/]+/log$"})
	require.Contains(t, perms, APIPermission{Method: http.MethodGet, Path: "^/api/v2/agent/[^/]+/pty$"})
	require.NotContains(t, perms, APIPermission{Method: http.MethodPut, Path: "^/api/v2/platform/runtime-config$"})

	adminPerms := PermissionsForScopes([]string{"system:write"}, true)
	require.Contains(t, adminPerms, APIPermission{Method: http.MethodPut, Path: "^/api/v2/platform/runtime-config$"})
	require.Contains(t, adminPerms, APIPermission{Method: http.MethodPost, Path: "^/api/v2/platform/master/upgrade$"})

	// agent:read must not grant log, pty, or tunnel/dial.
	agentRead := PermissionsForScopes([]string{"agent:read"}, true)
	require.NotContains(t, agentRead, APIPermission{Method: http.MethodGet, Path: "^/api/v2/agent/[^/]+/log$"})
	require.NotContains(t, agentRead, APIPermission{Method: http.MethodGet, Path: "^/api/v2/agent/[^/]+/pty$"})
	require.NotContains(t, agentRead, APIPermission{Method: http.MethodGet, Path: "^/api/v2/agent/[^/]+/tunnel/dial$"})

	// HasScope helper.
	require.True(t, HasScope([]string{"agent_log:read"}, "agent_log:read"))
	require.False(t, HasScope([]string{"agent:read"}, "agent_log:read"))
	require.False(t, HasScope([]string{"agent_log:read"}, ""))
}
