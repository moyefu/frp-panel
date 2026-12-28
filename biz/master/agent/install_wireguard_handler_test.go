package agent

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestInstallAgentWireGuardValidationAndAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	instance := newUpdateAgentTestDB(t)
	db := instance.GetDBManager().GetDefaultDB()
	owner := &models.UserEntity{UserID: 1, TenantID: 1, Status: models.STATUS_NORMAL}
	require.NoError(t, db.Create(&models.Agent{AgentID: "wg-a1", Name: "win1", Secret: "sec1", TenantID: 1, OwnerUserID: 1, Version: 1}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "wg-a2", Name: "win2", Secret: "sec2", TenantID: 1, OwnerUserID: 2, Version: 1}).Error)

	router := gin.New()
	router.POST("/api/v2/agent/install_wireguard", func(c *gin.Context) {
		if c.GetHeader("X-Test-Auth") == "1" {
			c.Set(defs.UserInfoKey, owner)
		}
		InstallAgentWireGuard(instance)(c)
	})

	doPost := func(auth bool, body map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/v2/agent/install_wireguard", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if auth {
			req.Header.Set("X-Test-Auth", "1")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Missing agent_id -> 400
	require.Equal(t, http.StatusBadRequest, doPost(true, map[string]any{}).Code)

	// Invalid download_url -> 400
	require.Equal(t, http.StatusBadRequest, doPost(true, map[string]any{
		"agent_id":     "wg-a1",
		"download_url": "ftp://example.com/wg.msi",
	}).Code)

	// Invalid http_proxy -> 400
	require.Equal(t, http.StatusBadRequest, doPost(true, map[string]any{
		"agent_id":   "wg-a1",
		"http_proxy": "socks5://127.0.0.1:1080",
	}).Code)

	// Unauthenticated -> 401
	require.Equal(t, http.StatusUnauthorized, doPost(false, map[string]any{
		"agent_id": "wg-a1",
	}).Code)

	// Foreign agent -> 404 (IDOR protection)
	require.Equal(t, http.StatusNotFound, doPost(true, map[string]any{
		"agent_id": "wg-a2",
	}).Code)

	// Owned but offline agent -> 409
	require.Equal(t, http.StatusConflict, doPost(true, map[string]any{
		"agent_id": "wg-a1",
	}).Code)
}
