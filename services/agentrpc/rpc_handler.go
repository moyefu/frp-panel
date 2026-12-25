package agentrpc

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/google/uuid"
	"github.com/imroc/req/v3"
	"github.com/sourcegraph/conc"
	"github.com/sourcegraph/conc/panics"
	"github.com/sourcegraph/conc/pool"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
)

const agentRPCMaxHandlers = 8
const agentRPCResetAfterFailures = 2

var agentRPCRetryDelay = 3 * time.Second

const agentProtocolVersion = 1

var agentHeartbeatInterval = 10 * time.Second
var agentControlTimeout = 30 * time.Second

type masterClientResetter interface {
	Reset() error
}

type agentControlTimeoutError struct {
	err error
}

func (e agentControlTimeoutError) Error() string {
	return e.err.Error()
}

func (e agentControlTimeoutError) Unwrap() error {
	return e.err
}

func isAgentControlTimeout(err error) bool {
	var timeoutErr agentControlTimeoutError
	return errors.As(err, &timeoutErr)
}

type agentControlStream struct {
	stream         pb.Master_ConnectClient
	sendPermit     chan struct{}
	sessionID      string
	registrationID string
	pong           chan *pb.MasterMessage
}

func newAgentControlStream(stream pb.Master_ConnectClient) *agentControlStream {
	sender := &agentControlStream{stream: stream, sendPermit: make(chan struct{}, 1), registrationID: uuid.NewString(), pong: make(chan *pb.MasterMessage, 1)}
	sender.sendPermit <- struct{}{}
	return sender
}

func (s *agentControlStream) Send(ctx context.Context, message *pb.AgentMessage) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.sendPermit:
	}
	defer func() { s.sendPermit <- struct{}{} }()
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.stream.Send(message)
}

func (s *agentControlStream) CloseSend() error {
	<-s.sendPermit
	defer func() { s.sendPermit <- struct{}{} }()
	return s.stream.CloseSend()
}

func runAgentRPCAttempt(
	parent context.Context,
	session *atomic.Pointer[agentSession],
	appInstance app.Application,
	client pb.MasterClient,
	agentID,
	agentSecret string,
	handler func(*app.Context, *pb.MasterMessage) *pb.AgentMessage,
) error {
	if parent == nil {
		parent = context.Background()
	}
	if client == nil {
		return fmt.Errorf("master client is unavailable")
	}
	attemptCtx, cancelAttempt := context.WithCancel(parent)
	defer cancelAttempt()
	var timedOut atomic.Bool
	timeoutCancel := func() {
		timedOut.Store(true)
		cancelAttempt()
	}
	handshakeTimer := time.AfterFunc(agentControlTimeout, timeoutCancel)
	defer handshakeTimer.Stop()
	stream, err := client.Connect(attemptCtx)
	if err != nil {
		if timedOut.Load() && parent.Err() == nil {
			return agentControlTimeoutError{err: err}
		}
		return err
	}
	if stream == nil {
		return fmt.Errorf("agent control stream is unavailable")
	}
	control := newAgentControlStream(stream)
	// 每次连接尝试独占一个流，并在下次尝试开始前关闭。
	defer control.CloseSend()

	if err := sendAgentRegistration(attemptCtx, control, agentID, agentSecret); err != nil {
		if timedOut.Load() && parent.Err() == nil {
			return agentControlTimeoutError{err: err}
		}
		return err
	}
	if err := receiveAgentRegistrationAck(control, agentID); err != nil {
		if timedOut.Load() && parent.Err() == nil {
			return agentControlTimeoutError{err: err}
		}
		return err
	}
	if appInstance != nil {
		go reportAgentRuntimeEnv(attemptCtx, appInstance.GetConfig(), agentID, agentSecret)
	}
	if logManager := appInstance.GetStreamLogHookMgr(); logManager != nil {
		if err := logManager.OpenHistory(); err != nil {
			logger.Logger(attemptCtx).WithError(err).Warn("cannot open node log history; using live logs only")
		}
	}
	handshakeTimer.Stop()
	registered := &agentSession{ctx: attemptCtx, id: control.sessionID}
	session.Store(registered)
	defer session.CompareAndSwap(registered, nil)
	// 注册成功后触发业务重新读取，控制连接不负责执行配置。
	if controller := appInstance.GetAgentController(); controller != nil {
		controller.RequestSync()
		controller.RequestReport()
	}
	var heartbeat conc.WaitGroup
	heartbeat.Go(func() { sendAgentHeartbeats(attemptCtx, timeoutCancel, control, agentID) })
	defer func() { cancelAttempt(); heartbeat.Wait() }()
	err = receiveAgentControlMessages(attemptCtx, cancelAttempt, appInstance, control, agentID, handler)
	if err != nil && timedOut.Load() && parent.Err() == nil {
		return agentControlTimeoutError{err: err}
	}
	return err
}

// reportAgentRuntimeEnv 在注册建连后异步上报节点运行环境（容器/服务管理器信息）。
func reportAgentRuntimeEnv(ctx context.Context, cfg conf.Config, agentID, agentSecret string) {
	apiURL := strings.TrimRight(cfg.Agent.APIURL, "/")
	if apiURL == "" || agentID == "" || agentSecret == "" {
		return
	}
	client := req.C().SetTimeout(5 * time.Second)
	client.SetTLSClientConfig(&tls.Config{
		InsecureSkipVerify: cfg.Agent.TLSInsecureSkipVerify,
		MinVersion:         tls.VersionTLS12,
	})
	payload := struct {
		AgentID    string                `json:"agent_id"`
		Secret     string                `json:"secret"`
		RuntimeEnv bizupgrade.RuntimeEnv `json:"runtime_env"`
	}{
		AgentID:    agentID,
		Secret:     agentSecret,
		RuntimeEnv: bizupgrade.DetectRuntimeEnv(),
	}
	if _, err := client.R().SetContext(ctx).SetBodyJsonMarshal(payload).Post(apiURL + "/api/v2/agent/runtime-env"); err != nil {
		logger.Logger(context.Background()).WithError(err).Debug("report agent runtime env failed")
	}
}

// sendAgentRegistration 发送注册首包；此时尚未建立控制会话。
func sendAgentRegistration(
	ctx context.Context,
	control *agentControlStream,
	agentID,
	agentSecret string,
) error {
	data, err := proto.Marshal(&pb.AgentRegistration{ProtocolVersion: agentProtocolVersion, ProgramVersion: conf.GetVersion().GitVersion})
	if err != nil {
		return err
	}
	return control.Send(ctx, &pb.AgentMessage{
		Event: pb.Event_EVENT_REGISTER_AGENT, AgentId: agentID, RequestId: control.registrationID, Secret: agentSecret,
		Kind: pb.MessageKind_MESSAGE_KIND_REQUEST, Data: data,
	})
}

func receiveAgentRegistrationAck(control *agentControlStream, agentID string) error {
	message, err := control.stream.Recv()
	if err != nil {
		return err
	}
	registered := &pb.AgentRegistered{}
	if message == nil || message.GetAgentId() != agentID || message.GetSessionId() == "" ||
		message.GetRequestId() != control.registrationID || message.GetKind() != pb.MessageKind_MESSAGE_KIND_RESPONSE ||
		message.GetEvent() != pb.Event_EVENT_REGISTER_AGENT || proto.Unmarshal(message.GetData(), registered) != nil || registered.GetProtocolVersion() != agentProtocolVersion {
		return fmt.Errorf("invalid agent registration acknowledgement")
	}
	control.sessionID = message.GetSessionId()
	return nil
}

func receiveAgentControlMessages(
	ctx context.Context,
	cancelAttempt context.CancelFunc,
	appInstance app.Application,
	control *agentControlStream,
	agentID string,
	handler func(*app.Context, *pb.MasterMessage) *pb.AgentMessage,
) error {
	handlers := pool.New().WithMaxGoroutines(agentRPCMaxHandlers).WithErrors().WithFirstError()
	recvErr := receiveAndSubmitAgentMessages(ctx, cancelAttempt, appInstance, control, agentID, handler, handlers)
	cancelAttempt()
	handlerErr := waitAgentControlHandlers(handlers)
	if handlerErr != nil {
		return handlerErr
	}
	return recvErr
}

func waitAgentControlHandlers(handlers *pool.ErrorPool) error {
	var waitErr error
	var catcher panics.Catcher
	catcher.Try(func() { waitErr = handlers.Wait() })
	if recovered := catcher.Recovered(); recovered != nil {
		return recovered.AsError()
	}
	return waitErr
}

func receiveAndSubmitAgentMessages(
	ctx context.Context,
	cancelAttempt context.CancelFunc,
	appInstance app.Application,
	control *agentControlStream,
	agentID string,
	handler func(*app.Context, *pb.MasterMessage) *pb.AgentMessage,
	handlers *pool.ErrorPool,
) error {
	for {
		message, err := control.stream.Recv()
		if err != nil {
			return err
		}
		if message == nil {
			continue
		}
		if message.GetAgentId() != agentID || message.GetSessionId() != control.sessionID {
			return fmt.Errorf("master message identity or session mismatch")
		}
		switch message.GetKind() {
		case pb.MessageKind_MESSAGE_KIND_RESPONSE:
			if message.GetRequestId() == "" {
				return fmt.Errorf("response request id required")
			}
			if message.GetEvent() == pb.Event_EVENT_PONG {
				select {
				case control.pong <- message:
				default:
				}
			}
			continue
		case pb.MessageKind_MESSAGE_KIND_REQUEST, pb.MessageKind_MESSAGE_KIND_NOTIFICATION:
			if (message.GetKind() == pb.MessageKind_MESSAGE_KIND_REQUEST) != (message.GetRequestId() != "") {
				return fmt.Errorf("invalid master message request id")
			}
		default:
			return fmt.Errorf("invalid master message kind")
		}
		handlers.Go(func() error {
			return handleAgentControlMessage(ctx, cancelAttempt, appInstance, control, agentID, handler, message)
		})
	}
}

func handleAgentControlMessage(
	ctx context.Context,
	cancelAttempt context.CancelFunc,
	appInstance app.Application,
	control *agentControlStream,
	agentID string,
	handler func(*app.Context, *pb.MasterMessage) *pb.AgentMessage,
	request *pb.MasterMessage,
) (err error) {
	// 处理函数发生 panic 时取消本次连接，并在协程池边界转为退出错误。
	defer func() {
		if recovered := recover(); recovered != nil {
			cancelAttempt()
			panic(recovered)
		}
	}()
	// 通知不回复；不支持的请求返回 ControlError。
	var response *pb.AgentMessage
	if handler != nil {
		response = handler(app.NewContext(ctx, appInstance), request)
	}
	if request.GetKind() == pb.MessageKind_MESSAGE_KIND_NOTIFICATION {
		return nil
	}
	if response == nil {
		response = app.AgentErrorResponse(request, codes.Unimplemented, "agent event is not implemented")
	}
	response.AgentId = agentID
	response.SessionId = control.sessionID
	response.Kind = pb.MessageKind_MESSAGE_KIND_RESPONSE
	response.RequestId = request.GetRequestId()
	if err := control.Send(ctx, response); err != nil {
		cancelAttempt()
		return err
	}
	return nil
}

func startAgentRPCHandler(
	ctx context.Context,
	session *atomic.Pointer[agentSession],
	appInstance app.Application,
	client app.MasterClient,
	agentID,
	agentSecret string,
	retryDelay time.Duration,
	handler func(*app.Context, *pb.MasterMessage) *pb.AgentMessage,
) {
	// 上次尝试取消处理函数并关闭流后，才开始重试。
	consecutiveFailures := 0
	for ctx.Err() == nil {
		err := runAgentRPCAttempt(ctx, session, appInstance, client.Call(), agentID, agentSecret, handler)
		if ctx.Err() != nil {
			return
		}
		consecutiveFailures++
		logger.Logger(ctx).WithError(err).Warnf("agent control attempt ended; retrying")
		if isAgentControlTimeout(err) || consecutiveFailures >= agentRPCResetAfterFailures {
			if resetter, ok := client.(masterClientResetter); ok {
				if resetErr := resetter.Reset(); resetErr != nil {
					logger.Logger(ctx).WithError(resetErr).Warn("cannot reset master RPC connection")
				} else {
					logger.Logger(ctx).Warn("reset master RPC connection after control failure")
					consecutiveFailures = 0
				}
			}
		}
		if !waitAgentRPCRetry(ctx, retryDelay) {
			return
		}
	}
}

func waitAgentRPCRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// sendAgentHeartbeats 维持注册后的控制会话，业务 RPC 使用 GetCli()。
func sendAgentHeartbeats(ctx context.Context, cancelAttempt context.CancelFunc, control *agentControlStream, agentID string) {
	ticker := time.NewTicker(agentHeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		requestID := uuid.NewString()
		timer := time.AfterFunc(agentControlTimeout, cancelAttempt)
		err := control.Send(ctx, &pb.AgentMessage{AgentId: agentID, SessionId: control.sessionID,
			RequestId: requestID, Kind: pb.MessageKind_MESSAGE_KIND_REQUEST, Event: pb.Event_EVENT_PING})
		if err != nil {
			timer.Stop()
			cancelAttempt()
			return
		}
		for {
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case pong := <-control.pong:
				if pong.GetRequestId() != requestID {
					continue
				}
			}
			timer.Stop()
			break
		}
	}
}
