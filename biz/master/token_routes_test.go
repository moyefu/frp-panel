package master

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/cache/apitoken"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUnifiedTokensLifecycleAndIsolation(t *testing.T) {
	instance, owner := newConfiguredTunnelDialTestApp(t)
	instance.GetDBManager().Init()
	db := instance.GetDBManager().GetDefaultDB()
	// Make owner normal user first, and create an admin user.
	require.NoError(t, db.Model(&models.User{}).Where("user_id = ?", owner.UserID).Update("role", defs.UserRole_Normal).Error)
	admin := &models.UserEntity{
		UserName: "admin-tok",
		Email:    "admin-tok@example.com",
		TenantID: owner.TenantID,
		Role:     defs.UserRole_Admin,
	}
	require.NoError(t, dao.NewMutation(app.NewContext(context.Background(), instance)).CreateUser(admin))
	ownerJWT := conf.GetJWTWithAllPermission(instance.GetConfig(), owner.UserID)
	adminJWT := conf.GetJWTWithAllPermission(instance.GetConfig(), admin.UserID)

	router := gin.New()
	ConfigureRouter(instance, router)

	callJSON := func(method, path, auth, body string) (int, map[string]any) {
		var reader *strings.Reader
		if body == "" {
			reader = strings.NewReader("")
		} else {
			reader = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set(defs.AuthorizationKey, auth)
		}
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		var out map[string]any
		_ = json.Unmarshal(resp.Body.Bytes(), &out)
		return resp.Code, out
	}

	// 1. Non-admin cannot grant system scopes.
	code, _ := callJSON(http.MethodPost, "/api/v2/user/tokens/create", ownerJWT, `{"type":"api","name":"bad-sys","scopes":["system:read"]}`)
	require.Equal(t, http.StatusForbidden, code)
	code, _ = callJSON(http.MethodPost, "/api/v2/user/tokens/create", ownerJWT, `{"type":"mcp","name":"bad-mcp-tunnel","scopes":["agent_tunnel:write"]}`)
	require.Equal(t, http.StatusBadRequest, code)

	// 2. Create API, Join, and MCP tokens.
	code, apiResp := callJSON(http.MethodPost, "/api/v2/user/tokens/create", ownerJWT, `{"type":"api","name":"ci-agent","remark":"readonly agent","scopes":["agent:read"]}`)
	require.Equal(t, http.StatusOK, code, apiResp)
	apiBody := apiResp["body"].(map[string]any)
	apiPlain := apiBody["token"].(string)
	apiInfo := apiBody["info"].(map[string]any)
	apiID := apiInfo["id"].(string)
	require.True(t, strings.HasPrefix(apiPlain, apitoken.APITokenAPIPrefix))
	require.Contains(t, apiInfo["token_prefix"].(string), "...")

	code, joinResp := callJSON(http.MethodPost, "/api/v2/user/tokens/create", ownerJWT, `{"type":"join","name":"node-join","remark":"for docker"}`)
	require.Equal(t, http.StatusOK, code, joinResp)
	joinBody := joinResp["body"].(map[string]any)
	joinPlain := joinBody["token"].(string)
	joinID := joinBody["info"].(map[string]any)["id"].(string)
	require.Regexp(t, `^frpp_[A-Za-z0-9_-]{43}$`, joinPlain)

	code, mcpResp := callJSON(http.MethodPost, "/api/v2/user/tokens/create", adminJWT, `{"type":"mcp","name":"ai-ops","remark":"debug mcp","scopes":["agent:read","system:read"]}`)
	require.Equal(t, http.StatusOK, code, mcpResp)
	mcpBody := mcpResp["body"].(map[string]any)
	mcpPlain := mcpBody["token"].(string)
	require.True(t, strings.HasPrefix(mcpPlain, apitoken.APITokenMCPPrefix))

	// 3. Join token cannot be edited.
	code, _ = callJSON(http.MethodPost, "/api/v2/user/tokens/update", ownerJWT, fmt.Sprintf(`{"id":%q,"name":"hacked","scopes":["agent:read"]}`, joinID))
	require.Equal(t, http.StatusBadRequest, code)

	// 4. API token respects module scopes and blocks token management / user update.
	code, res := callJSON(http.MethodPost, "/api/v2/agent/list", "Bearer "+apiPlain, `{}`)
	require.Equal(t, http.StatusOK, code)
	require.EqualValues(t, 200, res["code"])
	// Denied write route.
	_, res = callJSON(http.MethodPost, "/api/v2/agent/create", "Bearer "+apiPlain, `{"name":"nope"}`)
	require.NotEqualValues(t, 200, res["code"])
	// Denied log/pty/tunnel routes under agent:read.
	_, res = callJSON(http.MethodGet, "/api/v2/agent/some-id/log", "Bearer "+apiPlain, "")
	require.NotEqualValues(t, 200, res["code"])
	// Denied token management & user update (blocked by RBAC / RejectAPIToken).
	_, res = callJSON(http.MethodPost, "/api/v2/user/tokens/list", "Bearer "+apiPlain, `{}`)
	require.NotEqualValues(t, 200, res["code"])
	_, res = callJSON(http.MethodPost, "/api/v2/user/update", "Bearer "+apiPlain, `{}`)
	require.NotEqualValues(t, 200, res["code"])

	// 5. Update API token to add agent:write and clear remark; cache invalidates immediately.
	future := time.Now().Add(2 * time.Hour).UnixMilli()
	code, upd := callJSON(http.MethodPost, "/api/v2/user/tokens/update", ownerJWT, fmt.Sprintf(`{"id":%q,"name":"ci-agent-rw","remark":"","scopes":["agent:read","agent:write"],"expires_at_ms":%d}`, apiID, future))
	require.Equal(t, http.StatusOK, code, upd)
	updInfo := upd["body"].(map[string]any)["info"].(map[string]any)
	require.Equal(t, "ci-agent-rw", updInfo["name"])
	require.Equal(t, "", updInfo["remark"])
	require.EqualValues(t, future, updInfo["expires_at_ms"])

	_, res = callJSON(http.MethodPost, "/api/v2/agent/create", "Bearer "+apiPlain, `{"name":"allowed-now"}`)
	require.EqualValues(t, 200, res["code"], res)

	// Clear expiration -> never expires.
	code, upd = callJSON(http.MethodPost, "/api/v2/user/tokens/update", ownerJWT, fmt.Sprintf(`{"id":%q,"name":"ci-agent-rw","remark":"perm","scopes":["agent:read"],"clear_expires_at":true}`, apiID))
	require.Equal(t, http.StatusOK, code, upd)
	require.NotContains(t, upd["body"].(map[string]any)["info"].(map[string]any), "expires_at_ms")

	// 6. Strict 3-way isolation between /mcp and /api/v2/*.
	mcpReqBody := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	for _, badAuth := range []string{"", "Bearer " + apiPlain, "Bearer " + joinPlain, "Bearer " + adminJWT} {
		code, _ = callJSON(http.MethodPost, "/mcp", badAuth, mcpReqBody)
		require.Equal(t, http.StatusUnauthorized, code, "auth=%q", badAuth)
	}
	code, _ = callJSON(http.MethodPost, "/mcp", "Bearer "+mcpPlain, mcpReqBody)
	require.Equal(t, http.StatusOK, code)
	// MCP token cannot access /api/v2/*.
	_, res = callJSON(http.MethodPost, "/api/v2/agent/list", "Bearer "+mcpPlain, `{}`)
	require.NotEqualValues(t, 200, res["code"])

	// 7. Revoke -> Restore -> Delete lifecycle with immediate cache effect.
	code, _ = callJSON(http.MethodPost, "/api/v2/user/tokens/revoke", ownerJWT, fmt.Sprintf(`{"id":%q}`, apiID))
	require.Equal(t, http.StatusOK, code)
	_, res = callJSON(http.MethodPost, "/api/v2/agent/list", "Bearer "+apiPlain, `{}`)
	require.NotEqualValues(t, 200, res["code"])

	code, _ = callJSON(http.MethodPost, "/api/v2/user/tokens/restore", ownerJWT, fmt.Sprintf(`{"id":%q}`, apiID))
	require.Equal(t, http.StatusOK, code)
	_, res = callJSON(http.MethodPost, "/api/v2/agent/list", "Bearer "+apiPlain, `{}`)
	require.EqualValues(t, 200, res["code"])

	code, _ = callJSON(http.MethodPost, "/api/v2/user/tokens/delete", ownerJWT, fmt.Sprintf(`{"id":%q}`, apiID))
	require.Equal(t, http.StatusOK, code)
	_, res = callJSON(http.MethodPost, "/api/v2/agent/list", "Bearer "+apiPlain, `{}`)
	require.NotEqualValues(t, 200, res["code"])
	code, _ = callJSON(http.MethodPost, "/api/v2/user/tokens/delete", ownerJWT, fmt.Sprintf(`{"id":%q}`, apiID))
	require.Equal(t, http.StatusNotFound, code)

	// 8. List catalog omits system module for non-admin, includes it for admin.
	code, ownerList := callJSON(http.MethodPost, "/api/v2/user/tokens/list", ownerJWT, `{}`)
	require.Equal(t, http.StatusOK, code)
	ownerCatalog := ownerList["body"].(map[string]any)["catalog"].(map[string]any)
	for _, raw := range ownerCatalog["api_modules"].([]any) {
		require.NotEqual(t, "system", raw.(map[string]any)["id"])
	}
	code, adminList := callJSON(http.MethodPost, "/api/v2/user/tokens/list", adminJWT, `{}`)
	require.Equal(t, http.StatusOK, code)
	adminCatalog := adminList["body"].(map[string]any)["catalog"].(map[string]any)
	foundSystem := false
	for _, raw := range adminCatalog["mcp_modules"].([]any) {
		if raw.(map[string]any)["id"] == "system" {
			foundSystem = true
		}
	}
	require.True(t, foundSystem)
}
