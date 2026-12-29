package mcp

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/rpc"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
)

const (
	maxTerminalsPerUser    = 8
	maxTerminalBufferBytes = 512 << 10 // 512KB
	terminalIdleTTL        = 10 * time.Minute
	defaultTermWidth       = 120
	defaultTermHeight      = 36
	defaultWaitMs          = 2000
	defaultIdleMs          = 300
	defaultExecTimeoutMs   = 15000
	defaultMaxOutputBytes  = 64 << 10
)

var ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-Z\\-_]`)

type mcpTerminalSession struct {
	id          string
	agentID     string
	ownerUserID int
	tenantID    int
	createdAt   time.Time

	mu         sync.Mutex
	stream     pb.Master_PTYConnectServer
	sendMu     sync.Mutex
	buf        []byte
	truncated  bool
	closed     bool
	closeCause string
	lastUsedAt time.Time
	notify     chan struct{}
	cancel     context.CancelFunc
}

func (s *mcpTerminalSession) appendOutput(chunk []byte) {
	if len(chunk) == 0 {
		return
	}
	s.mu.Lock()
	s.buf = append(s.buf, chunk...)
	if len(s.buf) > maxTerminalBufferBytes {
		excess := len(s.buf) - maxTerminalBufferBytes
		s.buf = append([]byte(nil), s.buf[excess:]...)
		s.truncated = true
	}
	s.lastUsedAt = time.Now()
	close(s.notify)
	s.notify = make(chan struct{})
	s.mu.Unlock()
}

func (s *mcpTerminalSession) markClosed(reason string) {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		s.closeCause = reason
		close(s.notify)
		s.notify = make(chan struct{})
	}
	s.mu.Unlock()
}

func (s *mcpTerminalSession) snapshotAndClear(maxBytes int, stripANSI bool) (output string, truncated bool, closed bool) {
	s.mu.Lock()
	raw := s.buf
	s.buf = nil
	truncated = s.truncated
	s.truncated = false
	closed = s.closed
	s.lastUsedAt = time.Now()
	s.mu.Unlock()

	if maxBytes > 0 && len(raw) > maxBytes {
		raw = raw[len(raw)-maxBytes:]
		truncated = true
	}
	output = string(raw)
	if stripANSI {
		output = stripANSISequences(output)
	}
	return output, truncated, closed
}

func (s *mcpTerminalSession) waitForOutput(ctx context.Context, wait, idle time.Duration) {
	if wait <= 0 {
		return
	}
	deadline := time.Now().Add(wait)
	var idleTimer *time.Timer
	defer func() {
		if idleTimer != nil {
			idleTimer.Stop()
		}
	}()

	for {
		s.mu.Lock()
		hasData := len(s.buf) > 0
		closed := s.closed
		notify := s.notify
		s.mu.Unlock()

		if closed {
			return
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return
		}
		if hasData && idle > 0 {
			if idleTimer == nil {
				idleTimer = time.NewTimer(min(idle, remaining))
			} else {
				if !idleTimer.Stop() {
					select {
					case <-idleTimer.C:
					default:
					}
				}
				idleTimer.Reset(min(idle, remaining))
			}
			select {
			case <-ctx.Done():
				return
			case <-idleTimer.C:
				return
			case <-notify:
				continue
			}
		}

		waitTimer := time.NewTimer(remaining)
		select {
		case <-ctx.Done():
			waitTimer.Stop()
			return
		case <-waitTimer.C:
			return
		case <-notify:
			waitTimer.Stop()
			if idle <= 0 {
				return
			}
		}
	}
}

// TerminalSessionInfo summarizes an active MCP terminal session.
type TerminalSessionInfo struct {
	SessionID   string `json:"session_id"`
	AgentID     string `json:"agent_id"`
	CreatedAtMs int64  `json:"created_at_ms"`
	LastUsedMs  int64  `json:"last_used_at_ms"`
	BufferedLen int    `json:"buffered_bytes"`
	Closed      bool   `json:"closed"`
}

// TerminalIOResult represents the output returned by open/write/read/exec terminal operations.
type TerminalIOResult struct {
	SessionID string `json:"session_id,omitempty"`
	AgentID   string `json:"agent_id"`
	Output    string `json:"output"`
	Truncated bool   `json:"truncated,omitempty"`
	Closed    bool   `json:"closed"`
}

// TerminalManager pools stateful PTY sessions backed by Master's existing ShellPTYMgr.
type TerminalManager struct {
	appInstance app.Application
	mu          sync.Mutex
	sessions    map[string]*mcpTerminalSession
	reaperOnce  sync.Once
}

func newTerminalManager(appInstance app.Application) *TerminalManager {
	return &TerminalManager{
		appInstance: appInstance,
		sessions:    make(map[string]*mcpTerminalSession),
	}
}

func (m *TerminalManager) ensureReaper() {
	m.reaperOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			for range ticker.C {
				m.reapIdle(time.Now())
			}
		}()
	})
}

func (m *TerminalManager) reapIdle(now time.Time) {
	var expired []string
	m.mu.Lock()
	for id, sess := range m.sessions {
		sess.mu.Lock()
		idle := now.Sub(sess.lastUsedAt) >= terminalIdleTTL
		closed := sess.closed
		sess.mu.Unlock()
		if idle || closed {
			expired = append(expired, id)
		}
	}
	m.mu.Unlock()
	for _, id := range expired {
		m.forceClose(id)
	}
}

func (m *TerminalManager) Open(ctx *app.Context, user models.UserInfo, agentID string, width, height, waitMs int, stripANSI bool) (*TerminalIOResult, error) {
	m.ensureReaper()
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return nil, fmt.Errorf("agent_id is required")
	}
	if _, err := dao.NewQuery(ctx).GetAgent(user, agentID); err != nil {
		return nil, fmt.Errorf("agent not found or forbidden")
	}
	connector, err := rpc.GetAgentConnector(m.appInstance, agentID)
	if err != nil {
		return nil, fmt.Errorf("agent offline")
	}

	m.mu.Lock()
	activeCount := 0
	for _, s := range m.sessions {
		if s.ownerUserID == user.GetUserID() && s.tenantID == user.GetTenantID() {
			activeCount++
		}
	}
	if activeCount >= maxTerminalsPerUser {
		m.mu.Unlock()
		return nil, fmt.Errorf("maximum active terminal sessions (%d) reached; close an existing session first", maxTerminalsPerUser)
	}
	m.mu.Unlock()

	if width < 1 || width > 65535 {
		width = defaultTermWidth
	}
	if height < 1 || height > 65535 {
		height = defaultTermHeight
	}
	if waitMs <= 0 {
		waitMs = 800
	}
	if waitMs > 15000 {
		waitMs = 15000
	}

	sessionID := uuid.NewString()
	manager := m.appInstance.GetShellPTYMgr()
	if manager == nil {
		return nil, fmt.Errorf("PTY manager unavailable")
	}
	if err := manager.Reserve(sessionID, agentID); err != nil {
		return nil, err
	}

	startupCtx, stopStartup := context.WithTimeout(ctx, 20*time.Second)
	defer stopStartup()
	response, err := rpc.CallAgentConnector(app.NewContext(startupCtx, m.appInstance), connector, pb.Event_EVENT_START_PTY_CONNECT, &pb.StartPTYConnectRequest{
		SessionId: sessionID,
	})
	if err != nil {
		manager.Cancel(sessionID)
		return nil, err
	}
	payload := &pb.CommonResponse{}
	if err := proto.Unmarshal(response.GetData(), payload); err != nil || payload.GetData() != sessionID {
		manager.Cancel(sessionID)
		return nil, fmt.Errorf("agent failed to start PTY session")
	}
	stream, err := manager.WaitForStream(startupCtx, sessionID)
	if err != nil {
		manager.Cancel(sessionID)
		return nil, err
	}

	w, h := int32(width), int32(height)
	if err := stream.Send(&pb.PTYServerMessage{Width: &w, Height: &h}); err != nil {
		manager.Cancel(sessionID)
		return nil, err
	}

	sessCtx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	sess := &mcpTerminalSession{
		id:          sessionID,
		agentID:     agentID,
		ownerUserID: user.GetUserID(),
		tenantID:    user.GetTenantID(),
		createdAt:   now,
		lastUsedAt:  now,
		stream:      stream,
		notify:      make(chan struct{}),
		cancel:      cancel,
	}

	m.mu.Lock()
	m.sessions[sessionID] = sess
	m.mu.Unlock()

	go func() {
		defer func() {
			sess.markClosed("stream ended")
			manager.Cancel(sessionID)
		}()
		for {
			msg, err := stream.Recv()
			if err != nil || msg.GetDone() {
				return
			}
			sess.appendOutput(msg.GetData())
		}
	}()
	go func() {
		select {
		case <-sessCtx.Done():
		case <-connector.Done():
			sess.markClosed("agent disconnected")
			manager.Cancel(sessionID)
		}
	}()

	sess.waitForOutput(ctx, time.Duration(waitMs)*time.Millisecond, time.Duration(defaultIdleMs)*time.Millisecond)
	output, truncated, closed := sess.snapshotAndClear(defaultMaxOutputBytes, stripANSI)
	return &TerminalIOResult{
		SessionID: sessionID,
		AgentID:   agentID,
		Output:    output,
		Truncated: truncated,
		Closed:    closed,
	}, nil
}

func (m *TerminalManager) ownedSession(user models.UserInfo, sessionID string) (*mcpTerminalSession, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}
	m.mu.Lock()
	sess, exists := m.sessions[sessionID]
	m.mu.Unlock()
	if !exists || sess.ownerUserID != user.GetUserID() || sess.tenantID != user.GetTenantID() {
		return nil, fmt.Errorf("terminal session not found")
	}
	return sess, nil
}

func (m *TerminalManager) WriteAndRead(ctx context.Context, user models.UserInfo, sessionID, input string, width, height, waitMs, idleMs, maxBytes int, stripANSI bool) (*TerminalIOResult, error) {
	sess, err := m.ownedSession(user, sessionID)
	if err != nil {
		return nil, err
	}
	sess.mu.Lock()
	closed := sess.closed
	sess.lastUsedAt = time.Now()
	sess.mu.Unlock()
	if closed {
		out, trunc, _ := sess.snapshotAndClear(maxBytes, stripANSI)
		return &TerminalIOResult{SessionID: sess.id, AgentID: sess.agentID, Output: out, Truncated: trunc, Closed: true}, nil
	}

	msg := &pb.PTYServerMessage{Data: []byte(input)}
	if width >= 1 && width <= 65535 && height >= 1 && height <= 65535 {
		w, h := int32(width), int32(height)
		msg.Width = &w
		msg.Height = &h
	}
	sess.sendMu.Lock()
	sendErr := sess.stream.Send(msg)
	sess.sendMu.Unlock()
	if sendErr != nil {
		sess.markClosed(sendErr.Error())
		return nil, fmt.Errorf("failed to write to terminal: %w", sendErr)
	}

	if waitMs <= 0 {
		waitMs = defaultWaitMs
	}
	if waitMs > 60000 {
		waitMs = 60000
	}
	if idleMs < 0 {
		idleMs = 0
	}
	if maxBytes <= 0 || maxBytes > maxTerminalBufferBytes {
		maxBytes = defaultMaxOutputBytes
	}

	sess.waitForOutput(ctx, time.Duration(waitMs)*time.Millisecond, time.Duration(idleMs)*time.Millisecond)
	output, truncated, closed := sess.snapshotAndClear(maxBytes, stripANSI)
	return &TerminalIOResult{
		SessionID: sess.id,
		AgentID:   sess.agentID,
		Output:    output,
		Truncated: truncated,
		Closed:    closed,
	}, nil
}

func (m *TerminalManager) Read(ctx context.Context, user models.UserInfo, sessionID string, waitMs, maxBytes int, stripANSI bool) (*TerminalIOResult, error) {
	sess, err := m.ownedSession(user, sessionID)
	if err != nil {
		return nil, err
	}
	if waitMs < 0 {
		waitMs = 0
	}
	if waitMs > 60000 {
		waitMs = 60000
	}
	if maxBytes <= 0 || maxBytes > maxTerminalBufferBytes {
		maxBytes = defaultMaxOutputBytes
	}
	if waitMs > 0 {
		sess.waitForOutput(ctx, time.Duration(waitMs)*time.Millisecond, time.Duration(defaultIdleMs)*time.Millisecond)
	}
	output, truncated, closed := sess.snapshotAndClear(maxBytes, stripANSI)
	return &TerminalIOResult{
		SessionID: sess.id,
		AgentID:   sess.agentID,
		Output:    output,
		Truncated: truncated,
		Closed:    closed,
	}, nil
}

func (m *TerminalManager) List(user models.UserInfo) []TerminalSessionInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]TerminalSessionInfo, 0)
	for _, s := range m.sessions {
		if s.ownerUserID != user.GetUserID() || s.tenantID != user.GetTenantID() {
			continue
		}
		s.mu.Lock()
		out = append(out, TerminalSessionInfo{
			SessionID:   s.id,
			AgentID:     s.agentID,
			CreatedAtMs: s.createdAt.UnixMilli(),
			LastUsedMs:  s.lastUsedAt.UnixMilli(),
			BufferedLen: len(s.buf),
			Closed:      s.closed,
		})
		s.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAtMs < out[j].CreatedAtMs })
	return out
}

func (m *TerminalManager) Close(user models.UserInfo, sessionID string) error {
	sess, err := m.ownedSession(user, sessionID)
	if err != nil {
		return err
	}
	m.forceClose(sess.id)
	return nil
}

func (m *TerminalManager) forceClose(sessionID string) {
	m.mu.Lock()
	sess, exists := m.sessions[sessionID]
	if exists {
		delete(m.sessions, sessionID)
	}
	m.mu.Unlock()
	if !exists {
		return
	}
	sess.markClosed("closed")
	if sess.cancel != nil {
		sess.cancel()
	}
	if manager := m.appInstance.GetShellPTYMgr(); manager != nil {
		manager.Cancel(sessionID)
	}
}

func (m *TerminalManager) ExecOneShot(ctx *app.Context, user models.UserInfo, agentID, command string, timeoutMs, idleMs, maxBytes int, stripANSI bool) (*TerminalIOResult, error) {
	command = strings.TrimRight(command, "\r\n")
	if strings.TrimSpace(command) == "" {
		return nil, fmt.Errorf("command is required")
	}
	if timeoutMs <= 0 {
		timeoutMs = defaultExecTimeoutMs
	}
	if timeoutMs > 60000 {
		timeoutMs = 60000
	}
	if idleMs <= 0 {
		idleMs = 600
	}
	if maxBytes <= 0 || maxBytes > maxTerminalBufferBytes {
		maxBytes = defaultMaxOutputBytes
	}

	opened, err := m.Open(ctx, user, agentID, defaultTermWidth, defaultTermHeight, 500, false)
	if err != nil {
		return nil, err
	}
	defer m.forceClose(opened.SessionID)

	res, err := m.WriteAndRead(ctx, user, opened.SessionID, command+"\r", 0, 0, timeoutMs, idleMs, maxBytes, stripANSI)
	if err != nil {
		return nil, err
	}
	res.SessionID = ""
	return res, nil
}

func stripANSISequences(s string) string {
	cleaned := ansiEscapePattern.ReplaceAllString(s, "")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	// Normalize stray bare carriage returns cleanly.
	cleaned = string(bytes.ReplaceAll([]byte(cleaned), []byte("\r"), nil))
	return cleaned
}
