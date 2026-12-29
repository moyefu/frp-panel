package agent

import (
	"context"
	"encoding/json"
	"fmt"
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

// InstallAgentWireGuardData dispatches WireGuard installation to an owned online agent.
func InstallAgentWireGuardData(ctx *app.Context, agentID, downloadURL, httpProxy string) (map[string]any, int, error) {
	agentID = strings.TrimSpace(agentID)
	downloadURL = strings.TrimSpace(downloadURL)
	httpProxy = strings.TrimSpace(httpProxy)
	if agentID == "" {
		return nil, http.StatusBadRequest, fmt.Errorf("agent_id is required")
	}
	if !isValidOptionalHTTPURL(downloadURL) {
		return nil, http.StatusBadRequest, fmt.Errorf("download_url must be a valid http or https URL")
	}
	if !isValidOptionalHTTPURL(httpProxy) {
		return nil, http.StatusBadRequest, fmt.Errorf("http_proxy must be a valid http or https URL")
	}

	user := common.GetUserInfo(ctx)
	if user == nil || !user.Valid() {
		return nil, http.StatusUnauthorized, fmt.Errorf("invalid user")
	}
	if _, err := dao.NewQuery(ctx).GetAgent(user, agentID); err != nil {
		return nil, http.StatusNotFound, fmt.Errorf("agent not found")
	}
	appInstance := ctx.GetApp()
	connector, err := rpc.GetAgentConnector(appInstance, agentID)
	if err != nil {
		return nil, http.StatusConflict, err
	}

	payload, _ := json.Marshal(defs.AgentDataActionRequest{
		Action:      defs.AgentActionInstallWireGuard,
		DownloadURL: downloadURL,
		HTTPProxy:   httpProxy,
	})
	bizupgrade.DefaultTracker().RecordInstallDispatched(agentID, bizupgrade.ComponentWireGuard, downloadURL)
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	reply, err := rpc.CallAgentConnector(
		app.NewContext(callCtx, appInstance),
		connector,
		pb.Event_EVENT_DATA,
		wrapperspb.Bytes(payload),
	)
	if err != nil {
		bizupgrade.DefaultTracker().RecordInstallResult(agentID, bizupgrade.ComponentWireGuard, "", err)
		return nil, http.StatusInternalServerError, err
	}

	var wrapper wrapperspb.BytesValue
	if err := proto.Unmarshal(reply.GetData(), &wrapper); err != nil {
		bizupgrade.DefaultTracker().RecordInstallResult(agentID, bizupgrade.ComponentWireGuard, "", err)
		return nil, http.StatusInternalServerError, fmt.Errorf("invalid install wireguard envelope")
	}
	var resp defs.AgentDataActionResponse
	if err := json.Unmarshal(wrapper.GetValue(), &resp); err != nil {
		bizupgrade.DefaultTracker().RecordInstallResult(agentID, bizupgrade.ComponentWireGuard, "", err)
		return nil, http.StatusInternalServerError, fmt.Errorf("invalid install wireguard response")
	}
	bizupgrade.DefaultTracker().RecordInstallResult(agentID, bizupgrade.ComponentWireGuard, resp.ExecutablePath, nil)
	var updatedEnv *bizupgrade.RuntimeEnv
	if len(resp.RuntimeEnv) > 0 {
		var parsedEnv bizupgrade.RuntimeEnv
		if err := json.Unmarshal(resp.RuntimeEnv, &parsedEnv); err == nil {
			bizupgrade.DefaultTracker().RecordRuntimeEnv(agentID, parsedEnv)
			updatedEnv = &parsedEnv
		}
	}
	return map[string]any{
		"already_installed": resp.AlreadyInstalled,
		"executable_path":   resp.ExecutablePath,
		"runtime_env":       updatedEnv,
	}, http.StatusOK, nil
}

// InstallAgentWireGuard 下发官方 WireGuard for Windows 安装命令到指定在线节点。
func InstallAgentWireGuard(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req installWireGuardRequest
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.AgentID) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "agent_id is required"})
			return
		}
		ctxWithUser := app.NewContext(context.WithValue(c.Request.Context(), defs.UserInfoKey, common.GetUserInfo(c)), appInstance)
		body, status, err := InstallAgentWireGuardData(ctxWithUser, req.AgentID, req.DownloadURL, req.HTTPProxy)
		if err != nil {
			c.JSON(status, gin.H{"code": status, "msg": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"code": 200,
			"msg":  "success",
			"body": body,
		})
	}
}
