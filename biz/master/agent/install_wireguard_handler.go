package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/rpc"
	"github.com/gin-gonic/gin"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type installWireGuardRequest struct {
	AgentID     string `json:"agent_id"`
	DownloadURL string `json:"download_url"`
	HTTPProxy   string `json:"http_proxy"`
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

// InstallAgentWireGuard 下发官方 WireGuard for Windows 安装命令到指定在线节点。
func InstallAgentWireGuard(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req installWireGuardRequest
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.AgentID) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "agent_id is required"})
			return
		}
		req.AgentID = strings.TrimSpace(req.AgentID)
		req.DownloadURL = strings.TrimSpace(req.DownloadURL)
		req.HTTPProxy = strings.TrimSpace(req.HTTPProxy)
		if !isValidOptionalHTTPURL(req.DownloadURL) {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "download_url must be a valid http or https URL"})
			return
		}
		if !isValidOptionalHTTPURL(req.HTTPProxy) {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "http_proxy must be a valid http or https URL"})
			return
		}

		ctx := app.NewContext(c.Request.Context(), appInstance)
		user := common.GetUserInfo(c)
		if user == nil || !user.Valid() {
			c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "msg": "invalid user"})
			return
		}
		if _, err := dao.NewQuery(ctx).GetAgent(user, req.AgentID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "agent not found"})
			return
		}
		connector, err := rpc.GetAgentConnector(appInstance, req.AgentID)
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"code": 409, "msg": err.Error()})
			return
		}

		payload, _ := json.Marshal(defs.AgentDataActionRequest{
			Action:      defs.AgentActionInstallWireGuard,
			DownloadURL: req.DownloadURL,
			HTTPProxy:   req.HTTPProxy,
		})
		bizupgrade.DefaultTracker().RecordInstallDispatched(req.AgentID, bizupgrade.ComponentWireGuard, req.DownloadURL)
		callCtx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Minute)
		defer cancel()
		reply, err := rpc.CallAgentConnector(
			app.NewContext(callCtx, appInstance),
			connector,
			pb.Event_EVENT_DATA,
			wrapperspb.Bytes(payload),
		)
		if err != nil {
			bizupgrade.DefaultTracker().RecordInstallResult(req.AgentID, bizupgrade.ComponentWireGuard, "", err)
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": err.Error()})
			return
		}

		var wrapper wrapperspb.BytesValue
		if err := proto.Unmarshal(reply.GetData(), &wrapper); err != nil {
			bizupgrade.DefaultTracker().RecordInstallResult(req.AgentID, bizupgrade.ComponentWireGuard, "", err)
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "invalid install wireguard envelope"})
			return
		}
		var resp defs.AgentDataActionResponse
		if err := json.Unmarshal(wrapper.GetValue(), &resp); err != nil {
			bizupgrade.DefaultTracker().RecordInstallResult(req.AgentID, bizupgrade.ComponentWireGuard, "", err)
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "invalid install wireguard response"})
			return
		}
		bizupgrade.DefaultTracker().RecordInstallResult(req.AgentID, bizupgrade.ComponentWireGuard, resp.ExecutablePath, nil)
		var updatedEnv *bizupgrade.RuntimeEnv
		if len(resp.RuntimeEnv) > 0 {
			var parsedEnv bizupgrade.RuntimeEnv
			if err := json.Unmarshal(resp.RuntimeEnv, &parsedEnv); err == nil {
				bizupgrade.DefaultTracker().RecordRuntimeEnv(req.AgentID, parsedEnv)
				updatedEnv = &parsedEnv
			}
		}
		c.JSON(http.StatusOK, gin.H{
			"code": 200,
			"msg":  "success",
			"body": gin.H{
				"already_installed": resp.AlreadyInstalled,
				"executable_path":   resp.ExecutablePath,
				"runtime_env":       updatedEnv,
			},
		})
	}
}
