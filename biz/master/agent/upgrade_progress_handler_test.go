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
	router.POST("/api/v2/agent/install/report", ReportAgentInstallProgress(instance))
	router.POST("/api/v2/agent/runtime-env", ReportAgentRuntimeEnv(instance))
	router.POST("/api/v2/agent/upgrade/status", func(c *gin.Context) {
		c.Set(defs.UserInfoKey, owner)
		GetAgentUpgradeStatus(instance)(c)
	})
	router.POST("/api/v2/agent/upgrade/ignore", func(c *gin.Context) {
		c.Set(defs.UserInfoKey, owner)
		SetAgentUpgradeIgnore(instance)(c)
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

	// Runtime env report auth & scoping
	badEnv, _ := json.Marshal(map[string]any{
		"agent_id":    "upg-a1",
		"secret":      "wrong",
		"runtime_env": map[string]any{"os": "linux", "is_container": true},
	})
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/agent/runtime-env", bytes.NewReader(badEnv)))
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	goodEnv, _ := json.Marshal(map[string]any{
		"agent_id": "upg-a1",
		"secret":   "sec1",
		"runtime_env": map[string]any{
			"os":                  "linux",
			"arch":                "amd64",
			"is_container":        true,
			"container_runtime":   "docker",
			"has_service_manager": false,
		},
	})
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/agent/runtime-env", bytes.NewReader(goodEnv)))
	require.Equal(t, http.StatusOK, rec.Code)

	foreignEnv, _ := json.Marshal(map[string]any{
		"agent_id":    "upg-a2",
		"secret":      "sec2",
		"runtime_env": map[string]any{"os": "linux", "is_container": false},
	})
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/agent/runtime-env", bytes.NewReader(foreignEnv)))
	require.Equal(t, http.StatusOK, rec.Code)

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
			Items       map[string]bizupgrade.Progress   `json:"items"`
			RuntimeEnvs map[string]bizupgrade.RuntimeEnv `json:"runtime_envs"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, 200, resp.Code)
	require.Contains(t, resp.Body.Items, "upg-a1")
	require.NotContains(t, resp.Body.Items, "upg-a2")
	require.Equal(t, 42, resp.Body.Items["upg-a1"].Percent)
	require.Equal(t, bizupgrade.PhaseDownloading, resp.Body.Items["upg-a1"].Phase)
	require.Contains(t, resp.Body.RuntimeEnvs, "upg-a1")
	require.NotContains(t, resp.Body.RuntimeEnvs, "upg-a2")
	require.True(t, resp.Body.RuntimeEnvs["upg-a1"].IsContainer)
	require.Equal(t, "docker", resp.Body.RuntimeEnvs["upg-a1"].ContainerRuntime)

	// Reconnect while active after version change converges to succeeded
	bizupgrade.DefaultTracker().RecordDispatched("upg-a1", "v0.2.0", "v0.2.1", "")
	bizupgrade.DefaultTracker().OnAgentReconnected("upg-a1", "v0.2.1")
	got, ok := bizupgrade.DefaultTracker().Get("upg-a1")
	require.True(t, ok)
	require.Equal(t, bizupgrade.PhaseSucceeded, got.Phase)
	require.Equal(t, "v0.2.1", got.CurrentVersion)

	// Install progress report auth, validation, and scoping.
	badInstall, _ := json.Marshal(map[string]any{
		"agent_id": "upg-a1",
		"secret":   "wrong",
		"progress": map[string]any{"component": bizupgrade.ComponentWorkerd, "phase": bizupgrade.InstallPhaseDownloading, "percent": 30},
	})
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/agent/install/report", bytes.NewReader(badInstall)))
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	invalidComp, _ := json.Marshal(map[string]any{
		"agent_id": "upg-a1",
		"secret":   "sec1",
		"progress": map[string]any{"component": "unknown", "phase": bizupgrade.InstallPhaseDownloading, "percent": 30},
	})
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/agent/install/report", bytes.NewReader(invalidComp)))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	for _, tc := range []struct {
		id, secret string
		comp       bizupgrade.InstallComponent
		pct        int
	}{
		{"upg-a1", "sec1", bizupgrade.ComponentWorkerd, 64},
		{"upg-a2", "sec2", bizupgrade.ComponentWireGuard, 50},
	} {
		payload, _ := json.Marshal(map[string]any{
			"agent_id": tc.id,
			"secret":   tc.secret,
			"progress": map[string]any{
				"component":        tc.comp,
				"phase":            bizupgrade.InstallPhaseDownloading,
				"downloaded_bytes": 640,
				"total_bytes":      1000,
				"percent":          tc.pct,
			},
		})
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/agent/install/report", bytes.NewReader(payload)))
		require.Equal(t, http.StatusOK, rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v2/agent/upgrade/status", bytes.NewReader(statusReq))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var installStatusResp struct {
		Code int `json:"code"`
		Body struct {
			Installs map[string]map[bizupgrade.InstallComponent]bizupgrade.InstallProgress `json:"installs"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &installStatusResp))
	require.Equal(t, 200, installStatusResp.Code)
	require.Contains(t, installStatusResp.Body.Installs, "upg-a1")
	require.NotContains(t, installStatusResp.Body.Installs, "upg-a2")
	require.Equal(t, 64, installStatusResp.Body.Installs["upg-a1"][bizupgrade.ComponentWorkerd].Percent)

	// Upgrade ignore: missing agent_id -> 400
	badIgnore, _ := json.Marshal(map[string]any{"agent_id": "", "version": "v0.2.6"})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v2/agent/upgrade/ignore", bytes.NewReader(badIgnore))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Upgrade ignore: foreign agent -> 404
	foreignIgnore, _ := json.Marshal(map[string]any{"agent_id": "upg-a2", "version": "v0.2.6"})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v2/agent/upgrade/ignore", bytes.NewReader(foreignIgnore))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)

	// Upgrade ignore: set v0.2.6 on owned agent -> persisted and returned in /upgrade/status
	setIgnore, _ := json.Marshal(map[string]any{"agent_id": "upg-a1", "version": "v0.2.6"})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v2/agent/upgrade/ignore", bytes.NewReader(setIgnore))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v2/agent/upgrade/status", bytes.NewReader(statusReq))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var ignoreStatusResp struct {
		Code int `json:"code"`
		Body struct {
			IgnoredVersions map[string]string `json:"ignored_versions"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ignoreStatusResp))
	require.Equal(t, "v0.2.6", ignoreStatusResp.Body.IgnoredVersions["upg-a1"])
	require.NotContains(t, ignoreStatusResp.Body.IgnoredVersions, "upg-a2")

	// Clear ignore with empty version
	clearIgnore, _ := json.Marshal(map[string]any{"agent_id": "upg-a1", "version": ""})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v2/agent/upgrade/ignore", bytes.NewReader(clearIgnore))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v2/agent/upgrade/status", bytes.NewReader(statusReq))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	ignoreStatusResp.Body.IgnoredVersions = nil
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ignoreStatusResp))
	require.NotContains(t, ignoreStatusResp.Body.IgnoredVersions, "upg-a1")
}
