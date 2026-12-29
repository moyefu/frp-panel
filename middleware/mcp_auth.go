package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/cache/apitoken"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/gin-gonic/gin"
)

// MCPAuth strictly authenticates MCP tokens on /mcp.
// API tokens, join tokens, and normal JWT sessions are rejected with HTTP 401.
func MCPAuth(appInstance app.Application, apiTokenCache *apitoken.APITokenCache) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := strings.TrimSpace(c.Request.Header.Get(defs.AuthorizationKey))
		if len(raw) >= 7 && strings.EqualFold(raw[:7], "Bearer ") {
			raw = strings.TrimSpace(raw[7:])
		}
		if raw == "" || !strings.HasPrefix(raw, apitoken.APITokenPrefix) {
			rejectMCPAuth(c, "valid MCP bearer token required")
			return
		}

		appCtx := app.NewContext(c, appInstance)
		token, err := apiTokenCache.Authenticate(appCtx, raw, time.Now())
		if err != nil {
			rejectMCPAuth(c, "invalid, revoked, or expired MCP token")
			return
		}
		if token.EffectiveType() != defs.TokenTypeMCP {
			rejectMCPAuth(c, "only MCP tokens are allowed on /mcp")
			return
		}

		user, err := dao.NewQuery(appCtx).GetUserByUserID(token.OwnerUserID)
		if err != nil || !user.Valid() || token.TenantID != user.GetTenantID() {
			rejectMCPAuth(c, "invalid MCP token owner")
			return
		}

		c.Set(defs.UserIDKey, token.OwnerUserID)
		c.Set(defs.UserInfoKey, user)
		c.Set(defs.MCPTokenContextKey, token)
		c.Next()
	}
}

func rejectMCPAuth(c *gin.Context, msg string) {
	c.Header("WWW-Authenticate", "Bearer")
	c.JSON(http.StatusUnauthorized, gin.H{
		"jsonrpc": "2.0",
		"error": gin.H{
			"code":    -32001,
			"message": msg,
		},
		"id": nil,
	})
	c.Abort()
}
