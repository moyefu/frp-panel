package app

import (
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
)

func WrapperServerMsg[T any, U any](ctx *Context, req *pb.MasterMessage,
	handler func(*Context, *T) (*U, error)) *pb.AgentMessage {
	r := new(T)
	msgReq, ok := any(r).(proto.Message)
	if !ok {
		logger.Logger(ctx).Errorf("request type does not implement proto.Message")
		return AgentErrorResponse(req, codes.InvalidArgument, "invalid request payload")
	}
	if err := proto.Unmarshal(req.GetData(), msgReq); err != nil {
		logger.Logger(ctx).WithError(err).Errorf("cannot unmarshal")
		return AgentErrorResponse(req, codes.InvalidArgument, "invalid request payload")
	}

	resp, err := handler(ctx, r)
	if err != nil {
		logger.Logger(ctx).WithError(err).Errorf("handler error")
		return AgentErrorResponse(req, codes.Internal, err.Error())
	}

	message, ok := any(resp).(proto.Message)
	if !ok {
		return AgentErrorResponse(req, codes.Internal, "invalid response payload")
	}
	data, err := proto.Marshal(message)
	if err != nil {
		return AgentErrorResponse(req, codes.Internal, err.Error())
	}
	return &pb.AgentMessage{Event: req.GetEvent(), Data: data}
}

// AgentErrorResponse 按统一控制协议编码错误，并保留请求关联信息。
func AgentErrorResponse(request *pb.MasterMessage, code codes.Code, message string) *pb.AgentMessage {
	// 控制错误使用 protobuf 载荷，不再传递裸字符串。
	data, _ := proto.Marshal(&pb.ControlError{Code: int32(code), Message: message})
	return &pb.AgentMessage{AgentId: request.GetAgentId(), SessionId: request.GetSessionId(), RequestId: request.GetRequestId(),
		Kind: pb.MessageKind_MESSAGE_KIND_RESPONSE, Event: pb.Event_EVENT_ERROR, Data: data}
}
