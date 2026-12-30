package rpc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/wsgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/proto"
)

// MasterClient 持有到 Master 的连接，由创建它的运行入口负责关闭。
type MasterClient struct {
	mu     sync.RWMutex
	target string
	opts   []grpc.DialOption
	closed bool
	conn   *grpc.ClientConn
	cli    pb.MasterClient
}

func (m *MasterClient) Call() pb.MasterClient {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cli
}

// NewMasterCli 使用入口选定的地址和凭据构造连接；Call 可直接用于并发调用。
func NewMasterCli(info conf.ConnInfo, cred credentials.TransportCredentials, tlsInsecureSkipVerify bool) (*MasterClient, error) {
	var opts []grpc.DialOption
	target := info.Host
	switch info.Scheme {
	case conf.GRPC:
		if cred == nil {
			cred = insecure.NewCredentials()
		}
		opts = append(opts, grpc.WithTransportCredentials(cred))
	case conf.WS, conf.WSS:
		path := info.Path
		if path == "" || path == "/" {
			path = defs.DefaultRPCWSPath
		}
		wsURL := fmt.Sprintf("%s://%s%s", info.Scheme, info.Host, path)
		dialer := wsgrpc.WebsocketDialer(wsURL, http.Header{}, tlsInsecureSkipVerify)
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(dialer))
		target = "passthrough:///" + target
	default:
		return nil, fmt.Errorf("unsupported RPC scheme")
	}
	conn, err := grpc.NewClient(target, opts...)
	if err != nil {
		return nil, fmt.Errorf("create master RPC client: %w", err)
	}
	return &MasterClient{target: target, opts: opts, conn: conn, cli: pb.NewMasterClient(conn)}, nil
}

// Reset 重建底层 gRPC 连接并关闭旧连接，避免半开/僵死 WebSocket 连接持续超时。
func (m *MasterClient) Reset() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	next, err := grpc.NewClient(m.target, m.opts...)
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("recreate master RPC client: %w", err)
	}
	old := m.conn
	m.conn = next
	m.cli = pb.NewMasterClient(next)
	m.mu.Unlock()
	if old != nil {
		return old.Close()
	}
	return nil
}

// Close 在控制处理函数不再使用连接后关闭底层连接。
func (m *MasterClient) Close() error {
	m.mu.Lock()
	m.closed = true
	conn := m.conn
	m.conn = nil
	m.mu.Unlock()
	if conn != nil {
		return conn.Close()
	}
	return nil
}

func GetAgentCert(ctx context.Context, cfg conf.Config) ([]byte, error) {
	data, err := proto.Marshal(&pb.GetAgentCertRequest{AgentId: cfg.Agent.ID, Secret: cfg.Agent.Secret})
	if err != nil {
		return nil, err
	}
	client := utils.NewHTTPClientWithTLS(30*time.Second, cfg.Agent.TLSInsecureSkipVerify)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.Agent.APIURL, "/")+"/api/v2/agent/cert", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("fetch agent certificate: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-protobuf")
	result, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch agent certificate: %w", err)
	}
	defer result.Body.Close()
	body, err := io.ReadAll(result.Body)
	if err != nil {
		return nil, fmt.Errorf("fetch agent certificate: %w", err)
	}
	response := &pb.GetAgentCertResponse{}
	if result.StatusCode != http.StatusOK || proto.Unmarshal(body, response) != nil || response.GetStatus().GetCode() != pb.RespCode_RESP_CODE_SUCCESS || len(response.GetCert()) == 0 {
		return nil, fmt.Errorf("master rejected agent certificate request")
	}
	return response.GetCert(), nil
}

// CreateAgent 发出一次创建请求并读取节点身份。
func CreateAgent(ctx context.Context, cfg conf.AgentConfig, token, name string, reuseByName bool) (*pb.CreateAgentResponse, error) {
	// 1. 编码创建请求并发送给 Master。
	raw, err := proto.Marshal(&pb.CreateAgentRequest{
		Name:        name,
		Ephemeral:   cfg.Ephemeral,
		ReuseByName: reuseByName,
	})
	if err != nil {
		return nil, err
	}
	client := utils.NewHTTPClientWithTLS(30*time.Second, cfg.TLSInsecureSkipVerify)
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.APIURL, "/")+"/api/v2/agent/create", bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("create agent request failed; result unknown")
	}
	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set(defs.AuthorizationKey, token)
	result, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("create agent request canceled; result unknown: %w", ctx.Err())
		}
		return nil, errors.New("create agent request failed; result unknown")
	}
	defer result.Body.Close()
	body, err := io.ReadAll(result.Body)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("create agent request canceled; result unknown: %w", ctx.Err())
		}
		return nil, errors.New("create agent request failed; result unknown")
	}
	// 2. 校验响应并返回身份。
	if result.StatusCode != http.StatusOK {
		errorResponse := &pb.CommonResponse{}
		if proto.Unmarshal(body, errorResponse) == nil && errorResponse.GetStatus().GetCode() == pb.RespCode_RESP_CODE_CONFLICT {
			return nil, errors.New("agent name is not unique; rename or delete the duplicate nodes")
		}
		return nil, fmt.Errorf("create agent rejected: HTTP %d", result.StatusCode)
	}
	response := &pb.CreateAgentResponse{}
	if proto.Unmarshal(body, response) != nil || response.GetStatus() == nil ||
		response.GetStatus().GetCode() != pb.RespCode_RESP_CODE_SUCCESS || response.GetAgent().GetAgentId() == "" || response.GetSecret() == "" {
		return nil, errors.New("invalid create agent response")
	}
	return response, nil
}
