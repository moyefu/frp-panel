package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func setupMasterUpgradeTestRouter(ctrl *masterUpgradeController, appInst app.Application) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v2/platform/master/upgrade/status", getMasterUpgradeStatusHandler(ctrl))
	r.POST("/api/v2/platform/master/upgrade", upgradeMasterHandler(appInst, ctrl))
	return r
}

func TestMasterUpgradeStatusAndValidation(t *testing.T) {
	appInst := app.NewApp()
	var cfg conf.Config
	cfg.App.GithubProxyUrl = "https://githubdown.moyefu.cn/"
	appInst.SetConfig(cfg)

	ctrl := newMasterUpgradeController()
	ctrl.detectRuntimeEnv = func() bizupgrade.RuntimeEnv {
		return bizupgrade.RuntimeEnv{
			OS:                "linux",
			Arch:              "amd64",
			OSPretty:          "Ubuntu 24.04",
			IsContainer:       false,
			HasServiceManager: true,
			ServiceManager:    "systemd",
		}
	}
	ctrl.getVersion = func() *conf.VersionInfo {
		return &conf.VersionInfo{GitVersion: "v0.2.4", Platform: "linux/amd64"}
	}

	router := setupMasterUpgradeTestRouter(ctrl, appInst)

	// GET status
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v2/platform/master/upgrade/status", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var statusResp struct {
		Body struct {
			Version            string                `json:"version"`
			Platform           string                `json:"platform"`
			DefaultServiceName string                `json:"default_service_name"`
			RuntimeEnv         bizupgrade.RuntimeEnv `json:"runtime_env"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &statusResp))
	require.Equal(t, "v0.2.4", statusResp.Body.Version)
	require.Equal(t, defaultMasterServiceName, statusResp.Body.DefaultServiceName)
	require.Equal(t, "Ubuntu 24.04", statusResp.Body.RuntimeEnv.OSPretty)

	// Invalid URL
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/platform/master/upgrade",
		bytes.NewBufferString(`{"download_url":"ftp://example.com/frpp"}`)))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Invalid version
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/platform/master/upgrade",
		bytes.NewBufferString(`{"version":"v0.2.5/../evil"}`)))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Containerized master rejected with 409
	ctrl.detectRuntimeEnv = func() bizupgrade.RuntimeEnv {
		return bizupgrade.RuntimeEnv{OS: "linux", Arch: "amd64", IsContainer: true, ContainerRuntime: "docker"}
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/platform/master/upgrade",
		bytes.NewBufferString(`{"version":"v0.2.5"}`)))
	require.Equal(t, http.StatusConflict, rec.Code)

	// Linux host without service manager rejected when restart_service=true
	ctrl.detectRuntimeEnv = func() bizupgrade.RuntimeEnv {
		return bizupgrade.RuntimeEnv{OS: "linux", Arch: "amd64", IsContainer: false, HasServiceManager: false}
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/platform/master/upgrade",
		bytes.NewBufferString(`{"version":"v0.2.5","restart_service":true}`)))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestMasterUpgradeLifecycleAndConcurrency(t *testing.T) {
	appInst := app.NewApp()
	var cfg conf.Config
	cfg.App.GithubProxyUrl = "https://githubdown.moyefu.cn/"
	appInst.SetConfig(cfg)

	started := make(chan bizupgrade.Options, 1)
	release := make(chan struct{})

	ctrl := newMasterUpgradeController()
	ctrl.detectRuntimeEnv = func() bizupgrade.RuntimeEnv {
		return bizupgrade.RuntimeEnv{
			OS:                "linux",
			Arch:              "amd64",
			IsContainer:       false,
			HasServiceManager: true,
			ServiceManager:    "systemd",
		}
	}
	ctrl.getVersion = func() *conf.VersionInfo {
		return &conf.VersionInfo{GitVersion: "v0.2.4", Platform: "linux/amd64"}
	}
	ctrl.runUpgrade = func(_ context.Context, opt bizupgrade.Options) (bizupgrade.StartResult, error) {
		started <- opt
		opt.OnProgress(bizupgrade.Progress{Phase: bizupgrade.PhaseDownloading, Percent: 50, DownloadedBytes: 500, TotalBytes: 1000})
		<-release
		opt.OnProgress(bizupgrade.Progress{Phase: bizupgrade.PhaseSucceeded, Percent: 100, FinishedAtMs: time.Now().UnixMilli()})
		return bizupgrade.StartResult{}, nil
	}

	router := setupMasterUpgradeTestRouter(ctrl, appInst)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v2/platform/master/upgrade",
		bytes.NewBufferString(`{"version":"v0.2.5"}`)))
	require.Equal(t, http.StatusOK, rec.Code)

	gotOpt := <-started
	require.Equal(t, "v0.2.5", gotOpt.Version)
	require.True(t, gotOpt.UseGithubProxy)
	require.Equal(t, "https://githubdown.moyefu.cn/", gotOpt.GithubProxy)
	require.Equal(t, defaultMasterServiceName, gotOpt.ServiceName)
	require.True(t, gotOpt.RestartService)
	require.True(t, gotOpt.Backup)

	// Concurrent call returns 409.
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/api/v2/platform/master/upgrade",
		bytes.NewBufferString(`{"version":"v0.2.5"}`)))
	require.Equal(t, http.StatusConflict, rec2.Code)

	close(release)
	require.Eventually(t, func() bool {
		ctrl.mu.Lock()
		running := ctrl.running
		ctrl.mu.Unlock()
		if running {
			return false
		}
		p, ok := ctrl.tracker.Get(masterUpgradeTrackerKey)
		return ok && p.Phase == bizupgrade.PhaseSucceeded && p.Percent == 100
	}, 2*time.Second, 20*time.Millisecond)

	// Failed run updates phase to failed.
	ctrl.runUpgrade = func(_ context.Context, _ bizupgrade.Options) (bizupgrade.StartResult, error) {
		return bizupgrade.StartResult{}, errors.New("boom")
	}
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, httptest.NewRequest(http.MethodPost, "/api/v2/platform/master/upgrade",
		bytes.NewBufferString(`{"version":"v0.2.6"}`)))
	require.Equal(t, http.StatusOK, rec3.Code)
	require.Eventually(t, func() bool {
		p, ok := ctrl.tracker.Get(masterUpgradeTrackerKey)
		return ok && p.Phase == bizupgrade.PhaseFailed && p.Error == "boom"
	}, 2*time.Second, 20*time.Millisecond)
}
