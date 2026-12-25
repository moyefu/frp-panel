package agent

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpgradeProgressHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	instance := newUpdateAgentTestDB(t)
	db := instance.GetDBManager().GetDefaultDB()
	owner := &models.UserEntity{UserID: 1, TenantID: 1, Status: models.STATUS_NORMAL}
	require.NoError(t, db.Create(&models.Agent{AgentID: "upg-a1", Name: "node1", Secret: "sec1", TenantID: 1, OwnerUserID: 1, Version: 1}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "upg-a2", Name: "node2", Secret: "sec2", TenantID: 1, OwnerUserID: 2, Version: 1}).Error)

	router := gin.New()
	router.POST("/api/v2/agent/upgrade/report", ReportAgentUpgradeProgress(instance))
	router.POST("/api/v2/agent/upgrade/status", func(c *gin.Context) {
		c.Set(defs.UserInfoKey, owner)
		GetAgentUpgradeStatus(instance)(c)
	})

	// Bad secret -> 401
	badPayload, _ := json.Marshal(map[string]any{
		"agent_id": "upg-a1",
		"secret":   "wrong",
		"progress": map[string]any{"phase": "downloading", "percent": 20},
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/agent/upgrade/report", bytes.NewReader(badPayload)))
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	// Valid reports for both owned and foreign agents
	for _, tc := range []struct {
		id, secret string
		pct        int
	}{
		{"upg-a1", "sec1", 42},
		{"upg-a2", "sec2", 80},
	} {
		payload, _ := json.Marshal(map[string]any{
			"agent_id": tc.id,
			"secret":   tc.secret,
			"progress": map[string]any{
				"phase":            bizupgrade.PhaseDownloading,
				"downloaded_bytes": 420,
				"total_bytes":      1000,
				"percent":          tc.pct,
			},
		})
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/agent/upgrade/report", bytes.NewReader(payload)))
		require.Equal(t, http.StatusOK, rec.Code)
	}

	// Owner query returns only upg-a1, not upg-a2
	statusReq, _ := json.Marshal(map[string]any{"agent_ids": []string{"upg-a1", "upg-a2"}})
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v2/agent/upgrade/status", bytes.NewReader(statusReq))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp struct {
		Code int `json:"code"`
		Body struct {
			Items map[string]bizupgrade.Progress `json:"items"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, 200, resp.Code)
	require.Contains(t, resp.Body.Items, "upg-a1")
	require.NotContains(t, resp.Body.Items, "upg-a2")
	require.Equal(t, 42, resp.Body.Items["upg-a1"].Percent)
	require.Equal(t, bizupgrade.PhaseDownloading, resp.Body.Items["upg-a1"].Phase)

	// Reconnect while active after version change converges to succeeded
	bizupgrade.DefaultTracker().RecordDispatched("upg-a1", "v0.2.0", "v0.2.1", "")
	bizupgrade.DefaultTracker().OnAgentReconnected("upg-a1", "v0.2.1")
	got, ok := bizupgrade.DefaultTracker().Get("upg-a1")
	require.True(t, ok)
	require.Equal(t, bizupgrade.PhaseSucceeded, got.Phase)
	require.Equal(t, "v0.2.1", got.CurrentVersion)
}
