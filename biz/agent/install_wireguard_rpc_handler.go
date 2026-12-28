package agent

import (
	"encoding/json"
	"net/http"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

var runInstallWireGuard = installWireGuard

func handleAgentDataAction(ctx *app.Context, message *pb.MasterMessage) *pb.AgentMessage {
	var wrapper wrapperspb.BytesValue
	if err := proto.Unmarshal(message.GetData(), &wrapper); err != nil {
		return app.AgentErrorResponse(message, codes.InvalidArgument, "invalid event data envelope")
	}
	var req defs.AgentDataActionRequest
	if err := json.Unmarshal(wrapper.GetValue(), &req); err != nil {
		return app.AgentErrorResponse(message, codes.InvalidArgument, "invalid event data payload")
	}
	switch req.Action {
	case defs.AgentActionInstallWireGuard:
		exePath, alreadyInstalled, err := runInstallWireGuard(ctx, req.DownloadURL, req.HTTPProxy)
		if err != nil {
			logger.Logger(ctx).WithError(err).Warn("install wireguard failed")
			return app.AgentErrorResponse(message, codes.Internal, err.Error())
		}
		if ctx != nil && ctx.GetApp() != nil {
			if controller := ctx.GetApp().GetAgentController(); controller != nil {
				controller.RequestSync()
			}
		}
		env := bizupgrade.DetectRuntimeEnv()
		envRaw, _ := json.Marshal(env)
		respBytes, _ := json.Marshal(defs.AgentDataActionResponse{
			Code:             http.StatusOK,
			Message:          "ok",
			AlreadyInstalled: alreadyInstalled,
			ExecutablePath:   exePath,
			RuntimeEnv:       envRaw,
		})
		outBytes, _ := proto.Marshal(wrapperspb.Bytes(respBytes))
		return &pb.AgentMessage{
			Event:     message.GetEvent(),
			AgentId:   message.GetAgentId(),
			RequestId: message.GetRequestId(),
			SessionId: message.GetSessionId(),
			Kind:      pb.MessageKind_MESSAGE_KIND_RESPONSE,
			Data:      outBytes,
		}
	default:
		return app.AgentErrorResponse(message, codes.Unimplemented, "unknown agent data action")
	}
}
