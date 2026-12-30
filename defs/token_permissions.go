package defs

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
)

const (
	TokenTypeAPI  = "api"
	TokenTypeJoin = "join"
	TokenTypeMCP  = "mcp"

	MCPTokenContextKey   = "frpp.mcp_token"
	IsAPITokenContextKey = "frpp.is_api_token"
	APITokenObjKey       = "frpp.api_token_obj"
)

// TokenPermissionModule defines one permission module aligned with openapi.yaml.
type TokenPermissionModule struct {
	ID          string          `json:"id"`
	ReadScope   string          `json:"read_scope,omitempty"`
	WriteScope  string          `json:"write_scope,omitempty"`
	AdminOnly   bool            `json:"admin_only,omitempty"`
	Dangerous   bool            `json:"dangerous,omitempty"`
	APIOnly     bool            `json:"api_only,omitempty"`
	ReadRoutes  []APIPermission `json:"read_routes,omitempty"`
	WriteRoutes []APIPermission `json:"write_routes,omitempty"`
}

var tokenPermissionModules = []TokenPermissionModule{
	{
		ID:        "platform",
		ReadScope: "platform:read",
		ReadRoutes: []APIPermission{
			{Method: http.MethodGet, Path: "^/api/v2/platform/baseinfo$"},
			{Method: http.MethodGet, Path: "^/api/v2/platform/overview$"},
			{Method: http.MethodGet, Path: "^/api/v2/platform/overview/traffic$"},
			{Method: http.MethodPost, Path: "^/api/v2/user/get$"},
		},
	},
	{
		ID:         "system",
		ReadScope:  "system:read",
		WriteScope: "system:write",
		AdminOnly:  true,
		ReadRoutes: []APIPermission{
			{Method: http.MethodGet, Path: "^/api/v2/platform/runtime-config$"},
			{Method: http.MethodGet, Path: "^/api/v2/platform/master/upgrade/status$"},
		},
		WriteRoutes: []APIPermission{
			{Method: http.MethodPut, Path: "^/api/v2/platform/runtime-config$"},
			{Method: http.MethodPost, Path: "^/api/v2/platform/master/upgrade$"},
		},
	},
	{
		ID:         "agent",
		ReadScope:  "agent:read",
		WriteScope: "agent:write",
		ReadRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/agent/list$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/status$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/metrics$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/upgrade/status$"},
			{Method: http.MethodGet, Path: "^/api/v2/agent/releases$"},
		},
		WriteRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/agent/create$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/delete$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/start$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/stop$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/upgrade$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/upgrade/ignore$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/install_workerd$"},
			{Method: http.MethodPost, Path: "^/api/v2/agent/install_wireguard$"},
		},
	},
	{
		ID:        "agent_log",
		ReadScope: "agent_log:read",
		ReadRoutes: []APIPermission{
			{Method: http.MethodGet, Path: "^/api/v2/agent/[^/]+/log$"},
		},
	},
	{
		ID:         "agent_pty",
		WriteScope: "agent_pty:write",
		Dangerous:  true,
		WriteRoutes: []APIPermission{
			{Method: http.MethodGet, Path: "^/api/v2/agent/[^/]+/pty$"},
		},
	},
	{
		ID:         "agent_tunnel",
		WriteScope: "agent_tunnel:write",
		Dangerous:  true,
		APIOnly:    true,
		WriteRoutes: []APIPermission{
			{Method: http.MethodGet, Path: "^/api/v2/agent/[^/]+/tunnel/dial$"},
		},
	},
	{
		ID:         "frp_server",
		ReadScope:  "frp_server:read",
		WriteScope: "frp_server:write",
		ReadRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/list$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/runtime$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/validate_raw_config$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/build_config$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/config_conversion/preview$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/traffic/history$"},
		},
		WriteRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/create$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/delete$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/structured_config/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/server/config_conversion/convert$"},
		},
	},
	{
		ID:         "frp_client",
		ReadScope:  "frp_client:read",
		WriteScope: "frp_client:write",
		ReadRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/list$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/runtime$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/validate_raw_config$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/build_config$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/config_conversion/preview$"},
		},
		WriteRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/create$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/delete$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/common_config/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/config_conversion/convert$"},
		},
	},
	{
		ID:         "frp_proxy",
		ReadScope:  "frp_proxy:read",
		WriteScope: "frp_proxy:write",
		ReadRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/proxy/list$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/proxy/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/proxy/validate_raw_config$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/proxy/config_conversion/preview$"},
		},
		WriteRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/proxy/create$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/proxy/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/proxy/delete$"},
		},
	},
	{
		ID:         "frp_visitor",
		ReadScope:  "frp_visitor:read",
		WriteScope: "frp_visitor:write",
		ReadRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/visitor/list$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/visitor/get$"},
		},
		WriteRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/visitor/create$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/visitor/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/frp/client/visitor/delete$"},
		},
	},
	{
		ID:         "worker",
		ReadScope:  "worker:read",
		WriteScope: "worker:write",
		ReadRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/worker/list$"},
			{Method: http.MethodPost, Path: "^/api/v2/worker/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/worker/runtime/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/worker/ingress/list$"},
		},
		WriteRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/worker/create$"},
			{Method: http.MethodPost, Path: "^/api/v2/worker/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/worker/delete$"},
			{Method: http.MethodPost, Path: "^/api/v2/worker/redeploy$"},
			{Method: http.MethodPost, Path: "^/api/v2/worker/ingress/create$"},
		},
	},
	{
		ID:         "wireguard",
		ReadScope:  "wireguard:read",
		WriteScope: "wireguard:write",
		ReadRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/wg/network/list$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/network/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/network/topology$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/route_events$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/diagnose$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/endpoint/list$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/endpoint/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/link/list$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/link/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/list$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/runtime/get$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/next_address$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/external_device_conf$"},
		},
		WriteRoutes: []APIPermission{
			{Method: http.MethodPost, Path: "^/api/v2/wg/network/create$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/network/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/network/delete$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/endpoint/create$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/endpoint/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/endpoint/delete$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/link/create$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/link/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/link/delete$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/create$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/update$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/delete$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/restart$"},
			{Method: http.MethodPost, Path: "^/api/v2/wg/rotate_key$"},
		},
	},
}

// IsValidTokenType checks whether tokenType is one of the supported types.
func IsValidTokenType(tokenType string) bool {
	switch tokenType {
	case TokenTypeAPI, TokenTypeJoin, TokenTypeMCP:
		return true
	default:
		return false
	}
}

// JoinTokenPermissions returns the fixed agent join permission.
func JoinTokenPermissions() []APIPermission {
	return []APIPermission{{
		Method: http.MethodPost,
		Path:   "^/api/v2/agent/create$",
	}}
}

// TokenPermissionCatalog returns the visible permission modules for the given token type and role.
func TokenPermissionCatalog(tokenType string, isAdmin bool) []TokenPermissionModule {
	if tokenType == TokenTypeJoin {
		return nil
	}
	out := make([]TokenPermissionModule, 0, len(tokenPermissionModules))
	for _, mod := range tokenPermissionModules {
		if mod.AdminOnly && !isAdmin {
			continue
		}
		if mod.APIOnly && tokenType == TokenTypeMCP {
			continue
		}
		cp := mod
		if len(mod.ReadRoutes) > 0 {
			cp.ReadRoutes = slices.Clone(mod.ReadRoutes)
		}
		if len(mod.WriteRoutes) > 0 {
			cp.WriteRoutes = slices.Clone(mod.WriteRoutes)
		}
		out = append(out, cp)
	}
	return out
}

// NormalizeAndValidateScopes validates requested scopes for the given token type and admin role,
// deduplicates them, and returns them in canonical module order.
func NormalizeAndValidateScopes(tokenType string, scopes []string, isAdmin bool) ([]string, error) {
	if tokenType == TokenTypeJoin {
		return nil, nil
	}
	if !IsValidTokenType(tokenType) {
		return nil, fmt.Errorf("invalid token type: %s", tokenType)
	}
	allowed := make(map[string]struct{}, len(tokenPermissionModules)*2)
	order := make([]string, 0, len(tokenPermissionModules)*2)
	for _, mod := range tokenPermissionModules {
		if mod.ReadScope != "" {
			order = append(order, mod.ReadScope)
		}
		if mod.WriteScope != "" {
			order = append(order, mod.WriteScope)
		}
		if mod.AdminOnly && !isAdmin {
			continue
		}
		if mod.APIOnly && tokenType == TokenTypeMCP {
			continue
		}
		if mod.ReadScope != "" {
			allowed[mod.ReadScope] = struct{}{}
		}
		if mod.WriteScope != "" {
			allowed[mod.WriteScope] = struct{}{}
		}
	}

	selected := make(map[string]struct{}, len(scopes))
	for _, raw := range scopes {
		scope := strings.TrimSpace(raw)
		if scope == "" {
			continue
		}
		if _, ok := allowed[scope]; !ok {
			// Give a clear error distinguishing unknown, admin-only, and API-only scopes.
			for _, mod := range tokenPermissionModules {
				if scope == mod.ReadScope || scope == mod.WriteScope {
					if mod.AdminOnly && !isAdmin {
						return nil, fmt.Errorf("admin permission required for scope %q", scope)
					}
					if mod.APIOnly && tokenType == TokenTypeMCP {
						return nil, fmt.Errorf("scope %q is only supported for API tokens", scope)
					}
				}
			}
			return nil, fmt.Errorf("unknown scope %q", scope)
		}
		selected[scope] = struct{}{}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("at least one permission scope is required")
	}

	normalized := make([]string, 0, len(selected))
	for _, scope := range order {
		if _, ok := selected[scope]; ok {
			normalized = append(normalized, scope)
		}
	}
	return normalized, nil
}

// PermissionsForScopes expands granted scopes into exact HTTP API permissions.
// Admin-only scopes are skipped when isAdmin is false.
func PermissionsForScopes(scopes []string, isAdmin bool) []APIPermission {
	if len(scopes) == 0 {
		return nil
	}
	selected := make(map[string]struct{}, len(scopes))
	for _, s := range scopes {
		selected[strings.TrimSpace(s)] = struct{}{}
	}
	var perms []APIPermission
	seen := make(map[APIPermission]struct{})
	add := func(routes []APIPermission) {
		for _, r := range routes {
			if _, ok := seen[r]; ok {
				continue
			}
			seen[r] = struct{}{}
			perms = append(perms, r)
		}
	}
	for _, mod := range tokenPermissionModules {
		if mod.AdminOnly && !isAdmin {
			continue
		}
		if mod.ReadScope != "" {
			if _, ok := selected[mod.ReadScope]; ok {
				add(mod.ReadRoutes)
			}
		}
		if mod.WriteScope != "" {
			if _, ok := selected[mod.WriteScope]; ok {
				add(mod.WriteRoutes)
			}
		}
	}
	return perms
}

// HasScope reports whether scopes contains required.
func HasScope(scopes []string, required string) bool {
	if required == "" {
		return false
	}
	return slices.Contains(scopes, required)
}
