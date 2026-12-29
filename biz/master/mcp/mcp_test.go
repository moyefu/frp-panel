package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/biz/master/shell"
	"github.com/VaalaCat/frp-panel/biz/master/streamlog"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/middleware"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/cache/apitoken"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/internal/testutil/rpctest"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

type mockControlStream struct {
	grpc.ServerStream
	app     app.Application
	agentID string
}

func (s *mockControlStream) Send(request *pb.MasterMessage) error {
	switch request.GetEvent() {
	case pb.Event_EVENT_START_STREAM_LOG:
		var start pb.StartSteamLogRequest
		_ = proto.Unmarshal(request.GetData(), &start)
		respData, _ := proto.Marshal(&pb.CommonResponse{})
		rpctest.Reply(s.app, request, &pb.AgentMessage{Event: request.GetEvent(), Data: respData})
		go func(sid string) {
			sub, err := s.app.GetAgentLogManager().Attach(s.agentID, sid)
			if err != nil {
				return
			}
			frame := logger.LogFrame{
				Type: "history",
				Entries: []logger.LogRecord{
					{ID: "1", Timestamp: 1700000000, Package: "frpc", Level: "info", Raw: "frpc started"},
				},
				Before:  "0001:0010",
				HasMore: true,
			}
			b, _ := json.Marshal(frame)
			sub.Push(string(b))
		}(start.GetSessionId())
	case pb.Event_EVENT_STOP_STREAM_LOG:
		respData, _ := proto.Marshal(&pb.CommonResponse{})
		rpctest.Reply(s.app, request, &pb.AgentMessage{Event: request.GetEvent(), Data: respData})
	case pb.Event_EVENT_START_PTY_CONNECT:
		var start pb.StartPTYConnectRequest
		_ = proto.Unmarshal(request.GetData(), &start)
		sid := start.GetSessionId()
		respData, _ := proto.Marshal(&pb.CommonResponse{Data: &sid})
		rpctest.Reply(s.app, request, &pb.AgentMessage{Event: request.GetEvent(), Data: respData})
		go func(sessionID string) {
			streamCtx, cancel := context.WithCancel(context.Background())
			defer cancel()
			mock := &mockPTYServerStream{
				ctx:    streamCtx,
				recvCh: make(chan *pb.PTYClientMessage, 16),
				sentCh: make(chan *pb.PTYServerMessage, 16),
			}
			doneCh, err := s.app.GetShellPTYMgr().Attach(sessionID, s.agentID, mock)
			if err != nil {
				return
			}
			mock.recvCh <- &pb.PTYClientMessage{Data: []byte("root@dbg:~# ")}
			for {
				select {
				case <-doneCh:
					return
				case in := <-mock.sentCh:
					if len(in.GetData()) > 0 {
						cmd := strings.TrimSpace(string(in.GetData()))
						mock.recvCh <- &pb.PTYClientMessage{Data: []byte("\x1b[32mOUT:" + cmd + "\x1b[0m\r\nroot@dbg:~# ")}
					}
				}
			}
		}(sid)
	}
	return nil
}

func (*mockControlStream) Recv() (*pb.AgentMessage, error) { return nil, context.Canceled }

type mockPTYServerStream struct {
	grpc.ServerStream
	ctx    context.Context
	recvCh chan *pb.PTYClientMessage
	sentCh chan *pb.PTYServerMessage
}

func (m *mockPTYServerStream) Context() context.Context { return m.ctx }
func (m *mockPTYServerStream) Send(msg *pb.PTYServerMessage) error {
	select {
	case m.sentCh <- msg:
	default:
	}
	return nil
}
func (m *mockPTYServerStream) Recv() (*pb.PTYClientMessage, error) {
	select {
	case <-m.ctx.Done():
		return nil, m.ctx.Err()
	case msg, ok := <-m.recvCh:
		if !ok {
			return nil, io.EOF
		}
		return msg, nil
	}
}

func newMCPTestEnv(t *testing.T) (app.Application, *models.UserEntity, *models.UserEntity, *apitoken.APITokenCache, *gin.Engine, *Server) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })

	manager := models.NewDBManager(defs.DBTypeSQLite3)
	manager.SetDB(defs.DBTypeSQLite3, defs.DBRoleDefault, db)
	manager.Init()

	instance := app.NewApp()
	instance.SetDBManager(manager)
	instance.SetAgentRecvMap(&sync.Map{})
	rpctest.NewBindings(t, instance)
	instance.SetAgentLogManager(streamlog.NewAgentLogManager())
	instance.SetShellPTYMgr(shell.NewPTYMgr())

	admin := &models.UserEntity{UserName: "mcp-admin", Email: "admin@mcp.local", TenantID: 1, Role: defs.UserRole_Admin}
	user := &models.UserEntity{UserName: "mcp-user", Email: "user@mcp.local", TenantID: 2, Role: defs.UserRole_Normal}
	ctx := app.NewContext(context.Background(), instance)
	require.NoError(t, dao.NewMutation(ctx).CreateUser(admin))
	require.NoError(t, dao.NewMutation(ctx).CreateUser(user))

	cache := apitoken.NewAPITokenCache()
	srv := NewServer(instance)
	router := gin.New()
	grp := router.Group("/mcp", middleware.MCPAuth(instance, cache))
	grp.POST("", srv.Handler())
	grp.GET("", srv.Handler())
	grp.DELETE("", srv.Handler())
	return instance, admin, user, cache, router, srv
}

func issueMCPToken(t *testing.T, instance app.Application, owner *models.UserEntity, scopes []string) string {
	t.Helper()
	plain, prefix := apitoken.GeneratePlaintext(defs.TokenTypeMCP)
	tok := &models.APIToken{
		ID:          uuid.NewString(),
		Type:        defs.TokenTypeMCP,
		Name:        "test-mcp",
		TokenPrefix: prefix,
		TokenHash:   apitoken.HashAPIToken(plain),
		Scopes:      scopes,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	require.NoError(t, dao.NewMutation(app.NewContext(context.Background(), instance)).CreateAPIToken(owner, tok))
	return plain
}

func mcpCall(t *testing.T, router *gin.Engine, method, bearer string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/mcp", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestMCPProtocolAndScopeFiltering(t *testing.T) {
	instance, admin, normal, _, router, _ := newMCPTestEnv(t)
	tokRead := issueMCPToken(t, instance, normal, []string{"agent:read"})
	tokAdmin := issueMCPToken(t, instance, admin, []string{"system:read", "agent:read"})

	// HTTP GET -> 405, DELETE -> 204.
	getRec := mcpCall(t, router, http.MethodGet, tokRead, "")
	require.Equal(t, http.StatusMethodNotAllowed, getRec.Code)
	delRec := mcpCall(t, router, http.MethodDelete, tokRead, "")
	require.Equal(t, http.StatusNoContent, delRec.Code)

	// initialize.
	initRec := mcpCall(t, router, http.MethodPost, tokRead, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	require.Equal(t, http.StatusOK, initRec.Code)
	var initResp map[string]any
	require.NoError(t, json.Unmarshal(initRec.Body.Bytes(), &initResp))
	require.Equal(t, "2025-06-18", initResp["result"].(map[string]any)["protocolVersion"])

	// notification -> 202 empty body.
	notifRec := mcpCall(t, router, http.MethodPost, tokRead, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	require.Equal(t, http.StatusAccepted, notifRec.Code)

	// tools/list filtered strictly to granted scopes.
	listRec := mcpCall(t, router, http.MethodPost, tokRead, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	require.Equal(t, http.StatusOK, listRec.Code)
	var listResp map[string]any
	require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &listResp))
	tools := listResp["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, raw := range tools {
		names[raw.(map[string]any)["name"].(string)] = true
	}
	require.True(t, names["list_agents"])
	require.False(t, names["create_agent"])
	require.False(t, names["get_agent_logs"])
	require.False(t, names["exec_agent_command"])
	require.False(t, names["get_system_runtime_config"])

	// Unauthorized tool call returns isError=true.
	deniedRec := mcpCall(t, router, http.MethodPost, tokRead, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"create_agent","arguments":{"name":"x"}}}`)
	require.Equal(t, http.StatusOK, deniedRec.Code)
	var deniedResp map[string]any
	require.NoError(t, json.Unmarshal(deniedRec.Body.Bytes(), &deniedResp))
	require.Equal(t, true, deniedResp["result"].(map[string]any)["isError"])

	// Admin token sees system:read tool.
	adminListRec := mcpCall(t, router, http.MethodPost, tokAdmin, `{"jsonrpc":"2.0","id":4,"method":"tools/list"}`)
	var adminListResp map[string]any
	require.NoError(t, json.Unmarshal(adminListRec.Body.Bytes(), &adminListResp))
	adminNames := map[string]bool{}
	for _, raw := range adminListResp["result"].(map[string]any)["tools"].([]any) {
		adminNames[raw.(map[string]any)["name"].(string)] = true
	}
	require.True(t, adminNames["get_system_runtime_config"])
	require.True(t, adminNames["list_agents"])
}

func TestMCPAgentLogsAndTerminalDebugging(t *testing.T) {
	instance, owner, other, _, router, _ := newMCPTestEnv(t)
	agentID := "agent-dbg-1"
	require.NoError(t, instance.GetDBManager().GetDefaultDB().Create(&models.Agent{
		AgentID:     agentID,
		Name:        "dbg-node",
		Secret:      "sec",
		TenantID:    owner.TenantID,
		OwnerUserID: owner.UserID,
		Version:     1,
	}).Error)

	// Attach a fake connected Agent connector that handles START_STREAM_LOG, STOP_STREAM_LOG, and START_PTY_CONNECT.
	stream := &mockControlStream{app: instance, agentID: agentID}
	conn := rpctest.NewConnector(agentID, stream)
	conn.AgentID = agentID
	rpctest.For(instance).Publish(conn)

	tokLog := issueMCPToken(t, instance, owner, []string{"agent_log:read"})
	tokPTY := issueMCPToken(t, instance, owner, []string{"agent_pty:write"})
	tokOther := issueMCPToken(t, instance, other, []string{"agent_log:read", "agent_pty:write"})

	// 1. Fetch agent logs.
	logRec := mcpCall(t, router, http.MethodPost, tokLog, `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"get_agent_logs","arguments":{"agent_id":"agent-dbg-1","limit":50}}}`)
	require.Equal(t, http.StatusOK, logRec.Code)
	var logResp map[string]any
	require.NoError(t, json.Unmarshal(logRec.Body.Bytes(), &logResp))
	sc := logResp["result"].(map[string]any)["structuredContent"].(map[string]any)
	require.Equal(t, true, sc["has_more"])
	require.Equal(t, "0001:0010", sc["before"])
	entries := sc["entries"].([]any)
	require.Len(t, entries, 1)
	require.Equal(t, "frpc started", entries[0].(map[string]any)["raw"])

	// 2. Open interactive terminal -> write -> list -> close.
	openRec := mcpCall(t, router, http.MethodPost, tokPTY, `{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"open_agent_terminal","arguments":{"agent_id":"agent-dbg-1","wait_ms":1000}}}`)
	var openResp map[string]any
	require.NoError(t, json.Unmarshal(openRec.Body.Bytes(), &openResp))
	openSC := openResp["result"].(map[string]any)["structuredContent"].(map[string]any)
	sid := openSC["session_id"].(string)
	require.NotEmpty(t, sid)
	require.Contains(t, openSC["output"].(string), "root@dbg:~#")

	// Cross-user cannot read/write/close another user's terminal session.
	otherRead := mcpCall(t, router, http.MethodPost, tokOther, `{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"read_agent_terminal","arguments":{"session_id":"`+sid+`"}}}`)
	var otherResp map[string]any
	require.NoError(t, json.Unmarshal(otherRead.Body.Bytes(), &otherResp))
	require.Equal(t, true, otherResp["result"].(map[string]any)["isError"])

	// Owner writes command and receives ANSI-stripped output.
	writeRec := mcpCall(t, router, http.MethodPost, tokPTY, `{"jsonrpc":"2.0","id":13,"method":"tools/call","params":{"name":"write_agent_terminal","arguments":{"session_id":"`+sid+`","input":"uname -a\n","wait_ms":2000,"idle_ms":150}}}`)
	var writeResp map[string]any
	require.NoError(t, json.Unmarshal(writeRec.Body.Bytes(), &writeResp))
	writeSC := writeResp["result"].(map[string]any)["structuredContent"].(map[string]any)
	require.Equal(t, "OUT:uname -a\nroot@dbg:~# ", writeSC["output"].(string))

	// Close terminal.
	closeRec := mcpCall(t, router, http.MethodPost, tokPTY, `{"jsonrpc":"2.0","id":14,"method":"tools/call","params":{"name":"close_agent_terminal","arguments":{"session_id":"`+sid+`"}}}`)
	require.Equal(t, http.StatusOK, closeRec.Code)

	// 3. One-shot exec command.
	execRec := mcpCall(t, router, http.MethodPost, tokPTY, `{"jsonrpc":"2.0","id":15,"method":"tools/call","params":{"name":"exec_agent_command","arguments":{"agent_id":"agent-dbg-1","command":"id","timeout_ms":3000,"idle_ms":150}}}`)
	var execResp map[string]any
	require.NoError(t, json.Unmarshal(execRec.Body.Bytes(), &execResp))
	execSC := execResp["result"].(map[string]any)["structuredContent"].(map[string]any)
	require.Contains(t, execSC["output"].(string), "OUT:id")
}
