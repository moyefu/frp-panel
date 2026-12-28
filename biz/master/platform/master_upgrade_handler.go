package platform

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
)

const (
	masterUpgradeTrackerKey  = "__master__"
	defaultMasterServiceName = "frpp-master-v02"
)

type masterUpgradeController struct {
	mu               sync.Mutex
	running          bool
	tracker          *bizupgrade.Tracker
	detectRuntimeEnv func() bizupgrade.RuntimeEnv
	getVersion       func() *conf.VersionInfo
	runUpgrade       func(context.Context, bizupgrade.Options) (bizupgrade.StartResult, error)
}

func newMasterUpgradeController() *masterUpgradeController {
	return &masterUpgradeController{
		tracker:          bizupgrade.NewTracker(),
		detectRuntimeEnv: bizupgrade.DetectRuntimeEnv,
		getVersion:       conf.GetVersion,
		runUpgrade:       bizupgrade.StartWithResult,
	}
}

var defaultMasterUpgrade = newMasterUpgradeController()

type masterUpgradeRequest struct {
	Version        string `json:"version"`
	DownloadURL    string `json:"download_url"`
	UseGithubProxy *bool  `json:"use_github_proxy"`
	GithubProxy    string `json:"github_proxy"`
	HTTPProxy      string `json:"http_proxy"`
	ServiceName    string `json:"service_name"`
	Backup         *bool  `json:"backup"`
	RestartService *bool  `json:"restart_service"`
}

func isValidOptionalHTTPURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	return (scheme == "http" || scheme == "https") && parsed.Host != ""
}

func isValidVersionToken(raw string) bool {
	if raw == "" {
		return true
	}
	if strings.ContainsAny(raw, " \t\r\n/\\") || strings.Contains(raw, "..") {
		return false
	}
	return true
}

func currentMasterVersion(ctrl *masterUpgradeController) conf.VersionInfo {
	if ctrl.getVersion != nil {
		if v := ctrl.getVersion(); v != nil {
			return *v
		}
	}
	return conf.VersionInfo{}
}

// GetMasterUpgradeStatus 返回 Master 当前版本、运行环境与自升级进度。
func GetMasterUpgradeStatus(_ app.Application) gin.HandlerFunc {
	return getMasterUpgradeStatusHandler(defaultMasterUpgrade)
}

func getMasterUpgradeStatusHandler(ctrl *masterUpgradeController) gin.HandlerFunc {
	return func(c *gin.Context) {
		env := ctrl.detectRuntimeEnv()
		ver := currentMasterVersion(ctrl)
		items := ctrl.tracker.GetManyWithVersions(
			[]string{masterUpgradeTrackerKey},
			map[string]string{masterUpgradeTrackerKey: ver.GitVersion},
		)
		var progress *bizupgrade.Progress
		if p, ok := items[masterUpgradeTrackerKey]; ok {
			copyVal := p
			progress = &copyVal
		}
		c.JSON(http.StatusOK, gin.H{
			"code": 200,
			"msg":  "success",
			"body": gin.H{
				"version":              ver.GitVersion,
				"git_commit":           ver.GitCommit,
				"build_date":           ver.BuildDate,
				"platform":             ver.Platform,
				"runtime_env":          env,
				"default_service_name": defaultMasterServiceName,
				"progress":             progress,
			},
		})
	}
}

// UpgradeMaster 触发宿主机部署 Master 的自升级流程（容器部署将被拒绝）。
func UpgradeMaster(appInstance app.Application) gin.HandlerFunc {
	return upgradeMasterHandler(appInstance, defaultMasterUpgrade)
}

func upgradeMasterHandler(appInstance app.Application, ctrl *masterUpgradeController) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req masterUpgradeRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid upgrade request payload"})
			return
		}

		req.Version = strings.TrimSpace(req.Version)
		req.DownloadURL = strings.TrimSpace(req.DownloadURL)
		req.GithubProxy = strings.TrimSpace(req.GithubProxy)
		req.HTTPProxy = strings.TrimSpace(req.HTTPProxy)
		req.ServiceName = strings.TrimSpace(req.ServiceName)

		if !isValidVersionToken(req.Version) {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid target version"})
			return
		}
		if !isValidOptionalHTTPURL(req.DownloadURL) {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "download_url must be a valid http or https URL"})
			return
		}
		if !isValidOptionalHTTPURL(req.GithubProxy) {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "github_proxy must be a valid http or https URL"})
			return
		}
		if !isValidOptionalHTTPURL(req.HTTPProxy) {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "http_proxy must be a valid http or https URL"})
			return
		}

		env := ctrl.detectRuntimeEnv()
		if env.IsContainer {
			c.JSON(http.StatusConflict, gin.H{"code": 409, "msg": "master is running inside a container; update the container image instead"})
			return
		}

		useGithubProxy := true
		if req.UseGithubProxy != nil {
			useGithubProxy = *req.UseGithubProxy
		}
		backup := true
		if req.Backup != nil {
			backup = *req.Backup
		}
		restartService := env.HasServiceManager
		if req.RestartService != nil {
			restartService = *req.RestartService
		}

		if restartService && env.OS == "linux" && !env.HasServiceManager {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "no supported system service manager detected; disable restart_service to replace binary only"})
			return
		}

		if req.DownloadURL == "" && req.Version == "" {
			req.Version = "latest"
		}
		if appInstance != nil {
			cfg := appInstance.GetConfig()
			if useGithubProxy && req.GithubProxy == "" {
				req.GithubProxy = strings.TrimSpace(cfg.App.GithubProxyUrl)
			}
			if req.HTTPProxy == "" {
				req.HTTPProxy = strings.TrimSpace(cfg.HTTP_PROXY)
			}
		}
		if restartService && req.ServiceName == "" {
			req.ServiceName = defaultMasterServiceName
		}

		ctrl.mu.Lock()
		if ctrl.running {
			ctrl.mu.Unlock()
			c.JSON(http.StatusConflict, gin.H{"code": 409, "msg": "master upgrade is already in progress"})
			return
		}
		ctrl.running = true
		ctrl.mu.Unlock()

		ver := currentMasterVersion(ctrl)
		nowMs := time.Now().UnixMilli()
		dispatched := bizupgrade.Progress{
			AgentID:         masterUpgradeTrackerKey,
			Phase:           bizupgrade.PhaseDispatched,
			PreviousVersion: ver.GitVersion,
			TargetVersion:   req.Version,
			DownloadURL:     req.DownloadURL,
			Percent:         0,
			StartedAtMs:     nowMs,
			UpdatedAtMs:     nowMs,
		}
		ctrl.tracker.RecordReport(masterUpgradeTrackerKey, dispatched)

		opts := bizupgrade.Options{
			Version:        req.Version,
			DownloadURL:    req.DownloadURL,
			UseGithubProxy: useGithubProxy,
			GithubProxy:    req.GithubProxy,
			HTTPProxy:      req.HTTPProxy,
			Backup:         backup,
			ServiceName:    req.ServiceName,
			RestartService: restartService,
			BinaryType:     conf.BinaryTypeFull,
			OnProgress: func(p bizupgrade.Progress) {
				p.AgentID = masterUpgradeTrackerKey
				if p.PreviousVersion == "" {
					p.PreviousVersion = ver.GitVersion
				}
				if p.TargetVersion == "" {
					p.TargetVersion = req.Version
				}
				ctrl.tracker.RecordReport(masterUpgradeTrackerKey, p)
			},
		}

		go func() {
			defer func() {
				ctrl.mu.Lock()
				ctrl.running = false
				ctrl.mu.Unlock()
			}()
			if _, err := ctrl.runUpgrade(context.Background(), opts); err != nil {
				ctrl.tracker.RecordReport(masterUpgradeTrackerKey, bizupgrade.Progress{
					AgentID:         masterUpgradeTrackerKey,
					Phase:           bizupgrade.PhaseFailed,
					PreviousVersion: ver.GitVersion,
					TargetVersion:   req.Version,
					DownloadURL:     req.DownloadURL,
					Error:           err.Error(),
					StartedAtMs:     nowMs,
					UpdatedAtMs:     time.Now().UnixMilli(),
					FinishedAtMs:    time.Now().UnixMilli(),
				})
			}
		}()

		c.JSON(http.StatusOK, gin.H{
			"code": 200,
			"msg":  "accepted",
			"body": gin.H{
				"progress": dispatched,
			},
		})
	}
}
