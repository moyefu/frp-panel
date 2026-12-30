package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/rpc"
	"github.com/gin-gonic/gin"
	"google.golang.org/protobuf/proto"
)

func parseRequestedBinaryType(ctx *app.Context) (string, error) {
	if ctx == nil || ctx.Context == nil {
		return "", nil
	}
	ginCtx, ok := ctx.Context.(*gin.Context)
	if !ok || ginCtx == nil {
		return "", nil
	}
	raw := strings.ToLower(strings.TrimSpace(ginCtx.Query("binary_type")))
	switch raw {
	case "", "auto":
		return "", nil
	case conf.BinaryTypeAgent, conf.BinaryTypeAgentLite, conf.BinaryTypeFull:
		return raw, nil
	default:
		return "", fmt.Errorf("invalid binary_type: %q (expected auto, agent, agent-lite, or full)", raw)
	}
}

// UpgradeAgent 先验证整批归属和在线连接，再向捕获的会话下发一次性升级命令。
func UpgradeAgent(ctx *app.Context, req *pb.UpgradeAgentRequest) (*pb.CommonResponse, error) {
	if len(req.GetAgentIds()) == 0 || len(req.GetAgentIds()) > 100 {
		return nil, fmt.Errorf("1 to 100 agent_ids required")
	}
	requestedBinaryType, err := parseRequestedBinaryType(ctx)
	if err != nil {
		return nil, err
	}
	useGithubProxy := true
	if req.UseGithubProxy != nil {
		useGithubProxy = req.GetUseGithubProxy()
	}

	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	connectors := make([]*defs.Connector, 0, len(req.GetAgentIds()))
	overrideURLs := make(map[string]string)
	seen := map[string]bool{}
	for _, id := range req.GetAgentIds() {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, err := dao.NewQuery(ctx).GetAgent(common.GetUserInfo(ctx), id); err != nil {
			return nil, err
		}
		connector, err := rpc.GetAgentConnector(ctx.GetApp(), id)
		if err != nil {
			return nil, err
		}
		if requestedBinaryType != "" && strings.TrimSpace(req.GetDownloadUrl()) == "" {
			env, ok := bizupgrade.DefaultTracker().GetRuntimeEnv(id)
			if !ok || strings.TrimSpace(env.OS) == "" || strings.TrimSpace(env.Arch) == "" {
				return nil, fmt.Errorf("agent %s has not reported OS/arch runtime env yet; use auto mode or custom download URL", id)
			}
			resolvedURL, err := bizupgrade.BuildReleaseDownloadURL(
				req.GetVersion(),
				env.OS,
				env.Arch,
				requestedBinaryType,
				useGithubProxy,
				req.GetGithubProxy(),
			)
			if err != nil {
				return nil, fmt.Errorf("build download URL for agent %s: %w", id, err)
			}
			overrideURLs[id] = resolvedURL
		}
		connectors = append(connectors, connector)
	}
	for _, connector := range connectors {
		command := proto.Clone(req).(*pb.UpgradeAgentRequest)
		command.AgentIds = []string{connector.AgentID}
		dispatchedURL := req.GetDownloadUrl()
		if perAgentURL, ok := overrideURLs[connector.AgentID]; ok {
			command.DownloadUrl = proto.String(perAgentURL)
			dispatchedURL = perAgentURL
		}
		reply, err := rpc.CallAgentConnector(app.NewContext(callCtx, ctx.GetApp()), connector, pb.Event_EVENT_UPGRADE_FRPP, command)
		if err != nil {
			return nil, fmt.Errorf("upgrade agent %s: %w", connector.AgentID, err)
		}
		response := &pb.CommonResponse{}
		if err := proto.Unmarshal(reply.GetData(), response); err != nil {
			return nil, err
		}
		if response.GetStatus() == nil || response.GetStatus().GetCode() != pb.RespCode_RESP_CODE_SUCCESS {
			return nil, fmt.Errorf("agent %s rejected upgrade: %s", connector.AgentID, response.GetStatus().GetMessage())
		}
		bizupgrade.DefaultTracker().RecordDispatched(connector.AgentID, connector.ProgramVersion, req.GetVersion(), dispatchedURL)
	}
	return &pb.CommonResponse{Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "accepted"}}, nil
}
