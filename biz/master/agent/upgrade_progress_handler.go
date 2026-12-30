package agent

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/rpc"
	"github.com/gin-gonic/gin"
)

const (
	maxUpgradeReportBodyBytes = 16 * 1024
	maxRuntimeEnvBodyBytes    = 8 * 1024
)

type upgradeReportBody struct {
	AgentID  string              `json:"agent_id"`
	Secret   string              `json:"secret"`
	Progress bizupgrade.Progress `json:"progress"`
}

type installReportBody struct {
	AgentID  string                     `json:"agent_id"`
	Secret   string                     `json:"secret"`
	Progress bizupgrade.InstallProgress `json:"progress"`
}

type runtimeEnvReportBody struct {
	AgentID    string                `json:"agent_id"`
	Secret     string                `json:"secret"`
	RuntimeEnv bizupgrade.RuntimeEnv `json:"runtime_env"`
}

type upgradeStatusRequest struct {
	AgentIDs []string `json:"agent_ids"`
}

type upgradeIgnoreRequest struct {
	AgentID string `json:"agent_id"`
	Version string `json:"version"`
}

// ReportAgentUpgradeProgress 接收节点上报的远程升级阶段与下载进度（使用节点 ID + Secret 鉴权）。
func ReportAgentUpgradeProgress(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		limited := io.LimitReader(c.Request.Body, maxUpgradeReportBodyBytes+1)
		raw, err := io.ReadAll(limited)
		if err != nil || len(raw) > maxUpgradeReportBodyBytes {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid upgrade report body"})
			return
		}
		var body upgradeReportBody
		if err := json.Unmarshal(raw, &body); err != nil || body.AgentID == "" || body.Secret == "" {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid upgrade report payload"})
			return
		}
		ctx := app.NewContext(c.Request.Context(), appInstance)
		record, err := dao.NewQuery(ctx).GetAgentForAuthentication(body.AgentID)
		if err != nil || subtle.ConstantTimeCompare([]byte(record.Secret), []byte(body.Secret)) != 1 {
			c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "msg": "invalid agent credential"})
			return
		}
		bizupgrade.DefaultTracker().RecordReport(body.AgentID, body.Progress)
		c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "ok"})
	}
}

// ReportAgentInstallProgress 接收节点上报的组件（workerd/WireGuard）安装阶段与下载进度（使用节点 ID + Secret 鉴权）。
func ReportAgentInstallProgress(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		limited := io.LimitReader(c.Request.Body, maxUpgradeReportBodyBytes+1)
		raw, err := io.ReadAll(limited)
		if err != nil || len(raw) > maxUpgradeReportBodyBytes {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid install report body"})
			return
		}
		var body installReportBody
		if err := json.Unmarshal(raw, &body); err != nil || body.AgentID == "" || body.Secret == "" || !bizupgrade.IsValidInstallComponent(body.Progress.Component) {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid install report payload"})
			return
		}
		ctx := app.NewContext(c.Request.Context(), appInstance)
		record, err := dao.NewQuery(ctx).GetAgentForAuthentication(body.AgentID)
		if err != nil || subtle.ConstantTimeCompare([]byte(record.Secret), []byte(body.Secret)) != 1 {
			c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "msg": "invalid agent credential"})
			return
		}
		bizupgrade.DefaultTracker().RecordInstallReport(body.AgentID, body.Progress)
		c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "ok"})
	}
}

// ReportAgentRuntimeEnv 接收节点上报的运行环境信息（容器环境与服务管理器能力）。
func ReportAgentRuntimeEnv(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		limited := io.LimitReader(c.Request.Body, maxRuntimeEnvBodyBytes+1)
		raw, err := io.ReadAll(limited)
		if err != nil || len(raw) > maxRuntimeEnvBodyBytes {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid runtime env body"})
			return
		}
		var body runtimeEnvReportBody
		if err := json.Unmarshal(raw, &body); err != nil || body.AgentID == "" || body.Secret == "" {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid runtime env payload"})
			return
		}
		ctx := app.NewContext(c.Request.Context(), appInstance)
		record, err := dao.NewQuery(ctx).GetAgentForAuthentication(body.AgentID)
		if err != nil || subtle.ConstantTimeCompare([]byte(record.Secret), []byte(body.Secret)) != 1 {
			c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "msg": "invalid agent credential"})
			return
		}
		bizupgrade.DefaultTracker().RecordRuntimeEnv(body.AgentID, body.RuntimeEnv)
		c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "ok"})
	}
}

// GetAgentUpgradeStatusData returns recent upgrade status, runtime env, and install progress for owned agents.
func GetAgentUpgradeStatusData(ctx *app.Context, agentIDs []string) (map[string]any, int, error) {
	if len(agentIDs) == 0 || len(agentIDs) > 100 {
		return nil, http.StatusBadRequest, fmt.Errorf("1 to 100 agent_ids required")
	}
	user := common.GetUserInfo(ctx)
	if user == nil || !user.Valid() {
		return nil, http.StatusUnauthorized, fmt.Errorf("invalid user")
	}
	q := dao.NewQuery(ctx)
	owned := make([]string, 0, len(agentIDs))
	ignoredVersions := make(map[string]string)
	seen := make(map[string]struct{}, len(agentIDs))
	for _, id := range agentIDs {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if record, err := q.GetAgent(user, id); err == nil {
			owned = append(owned, id)
			if v := strings.TrimSpace(record.IgnoredUpgradeVersion); v != "" {
				ignoredVersions[id] = v
			}
		}
	}
	appInstance := ctx.GetApp()
	currentVersions := make(map[string]string, len(owned))
	for _, id := range owned {
		if connector, err := rpc.GetAgentConnector(appInstance, id); err == nil && connector.ProgramVersion != "" {
			currentVersions[id] = connector.ProgramVersion
		}
	}
	items := bizupgrade.DefaultTracker().GetManyWithVersions(owned, currentVersions)
	runtimeEnvs := bizupgrade.DefaultTracker().GetManyRuntimeEnvs(owned)
	installs := bizupgrade.DefaultTracker().GetManyInstalls(owned)
	return map[string]any{
		"items":            items,
		"runtime_envs":     runtimeEnvs,
		"installs":         installs,
		"ignored_versions": ignoredVersions,
	}, http.StatusOK, nil
}

// SetAgentUpgradeIgnoreData sets or clears (when version is empty) the muted upgrade target version for an owned agent.
func SetAgentUpgradeIgnoreData(ctx *app.Context, agentID, version string) (map[string]any, int, error) {
	agentID = strings.TrimSpace(agentID)
	trimmedVersion := strings.TrimSpace(version)
	if agentID == "" {
		return nil, http.StatusBadRequest, fmt.Errorf("agent_id is required")
	}
	if len(trimmedVersion) > 64 {
		return nil, http.StatusBadRequest, fmt.Errorf("version must be at most 64 characters")
	}
	user := common.GetUserInfo(ctx)
	if user == nil || !user.Valid() {
		return nil, http.StatusUnauthorized, fmt.Errorf("invalid user")
	}
	if _, err := dao.NewQuery(ctx).GetAgent(user, agentID); err != nil {
		return nil, http.StatusNotFound, fmt.Errorf("agent not found")
	}
	if err := dao.NewMutation(ctx).UpdateAgentIgnoredUpgradeVersion(user, agentID, trimmedVersion); err != nil {
		return nil, http.StatusInternalServerError, err
	}
	return map[string]any{
		"agent_id":        agentID,
		"ignored_version": trimmedVersion,
	}, http.StatusOK, nil
}

// SetAgentUpgradeIgnore 设置或清除单个节点被忽略的升级提示版本（version 为空时恢复提示）。
func SetAgentUpgradeIgnore(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req upgradeIgnoreRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid upgrade ignore payload"})
			return
		}
		body, status, err := SetAgentUpgradeIgnoreData(app.NewContext(c, appInstance), req.AgentID, req.Version)
		if err != nil {
			c.JSON(status, gin.H{"code": status, "msg": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "success", "body": body})
	}
}

// GetAgentUpgradeStatus 查询当前用户所属节点的最近一次远程升级状态、下载进度与运行环境。
func GetAgentUpgradeStatus(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req upgradeStatusRequest
		if err := c.ShouldBindJSON(&req); err != nil || len(req.AgentIDs) == 0 || len(req.AgentIDs) > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "1 to 100 agent_ids required"})
			return
		}
		body, status, err := GetAgentUpgradeStatusData(app.NewContext(c, appInstance), req.AgentIDs)
		if err != nil {
			c.JSON(status, gin.H{"code": status, "msg": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "success", "body": body})
	}
}
