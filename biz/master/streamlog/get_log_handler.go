package streamlog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/biz/master/websocketorigin"
	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/rpc"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/sourcegraph/conc"
)

const stopStreamLogTimeout = 2 * time.Second

func GetLogHandler(instance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) { getLogHandler(c, instance) }
}

func getLogHandler(c *gin.Context, instance app.Application) {
	agentID := c.Param("agentID")
	if agentID == "" {
		c.JSON(http.StatusBadRequest, common.Err("agent id is empty"))
		return
	}
	appCtx := app.NewContext(c, instance)
	if _, err := dao.NewQuery(appCtx).GetAgent(common.GetUserInfo(appCtx), agentID); err != nil {
		c.JSON(http.StatusForbidden, common.Err("forbidden"))
		return
	}
	connector, err := rpc.GetAgentConnector(instance, agentID)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, common.Err("agent offline"))
		return
	}
	if !websocketorigin.AllowsSameHostOrMissing(c.Request) {
		c.JSON(http.StatusForbidden, common.Err("forbidden"))
		return
	}
	limit := logger.MaxLogPageEntries
	if value := c.Query("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil || limit < 1 || limit > logger.MaxLogPageEntries {
			c.JSON(http.StatusBadRequest, common.Err("invalid history limit"))
			return
		}
	}
	pkgs := strings.Split(c.Query("pkgs"), ",")
	if pkgs[0] == "all" || c.Query("pkgs") == "" {
		pkgs = nil
	}
	upgrader := websocket.Upgrader{CheckOrigin: websocketorigin.AllowsSameHostOrMissing}
	web, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer web.Close()
	sessionID := uuid.NewString()
	manager := instance.GetAgentLogManager()
	subscription, err := manager.Subscribe(agentID, sessionID)
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(c.Request.Context())
	var workers conc.WaitGroup
	stopStreamOnExit := false
	defer func() {
		cancel()
		manager.StopIfCurrent(agentID, subscription)
		_ = web.Close()
		workers.Wait()
		if stopStreamOnExit {
			stopAgentLogStream(instance, connector, sessionID)
		}
	}()
	web.SetReadLimit(1024)
	_ = web.SetReadDeadline(time.Now().Add(30 * time.Second))
	web.SetPongHandler(func(string) error { return web.SetReadDeadline(time.Now().Add(30 * time.Second)) })
	workers.Go(func() {
		defer cancel()
		for {
			if _, _, err := web.ReadMessage(); err != nil {
				return
			}
		}
	})
	workers.Go(func() {
		select {
		case <-ctx.Done():
		case <-connector.Done():
		case <-subscription.Done():
		}
		cancel()
		_ = web.Close()
	})
	workers.Go(func() {
		defer cancel()
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := web.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
					return
				}
			}
		}
	})
	startupCtx, stopStartup := context.WithTimeout(ctx, 30*time.Second)
	defer stopStartup()
	_, err = rpc.CallAgentConnector(app.NewContext(startupCtx, instance), connector, pb.Event_EVENT_START_STREAM_LOG, &pb.StartSteamLogRequest{
		SessionId:   sessionID,
		Pkgs:        pkgs,
		Before:      c.Query("before"),
		Limit:       uint32(limit),
		HistoryOnly: c.Query("follow") == "false",
	})
	stopStreamOnExit = !errors.Is(err, defs.ErrConnectorSendNotAttempted)
	if err != nil {
		_ = web.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = web.WriteJSON(map[string]string{"type": "error", "message": err.Error()})
		return
	}
	stopStartup()
	workers.Go(func() {
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case frame := <-subscription.Logs():
				subscription.Received(frame)
				if len(frame) > 12<<20 {
					return
				}
				_ = web.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if err := web.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
					return
				}
			}
		}
	})
	<-ctx.Done()
}

func stopAgentLogStream(instance app.Application, connector *defs.Connector, sessionID string) {
	ctx, cancel := context.WithTimeout(context.Background(), stopStreamLogTimeout)
	defer cancel()
	_, _ = rpc.CallAgentConnector(app.NewContext(ctx, instance), connector, pb.Event_EVENT_STOP_STREAM_LOG, &pb.StopStreamLogRequest{SessionId: sessionID})
}

// AgentLogSnapshot is a paginated historical log snapshot with optional live tail entries.
type AgentLogSnapshot struct {
	AgentID         string             `json:"agent_id"`
	Entries         []logger.LogRecord `json:"entries"`
	Before          string             `json:"before,omitempty"`
	HasMore         bool               `json:"has_more"`
	Truncated       bool               `json:"truncated,omitempty"`
	FollowedEntries []logger.LogRecord `json:"followed_entries,omitempty"`
}

// FetchAgentLogs subscribes to an owned online agent's log stream, collects the initial history
// page and optional follow window, then cleanly stops the stream.
func FetchAgentLogs(ctx *app.Context, agentID string, pkgs []string, before string, limit int, followDuration time.Duration) (*AgentLogSnapshot, error) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return nil, fmt.Errorf("agent_id is required")
	}
	if _, err := dao.NewQuery(ctx).GetAgent(common.GetUserInfo(ctx), agentID); err != nil {
		return nil, fmt.Errorf("agent not found or forbidden")
	}
	instance := ctx.GetApp()
	connector, err := rpc.GetAgentConnector(instance, agentID)
	if err != nil {
		return nil, fmt.Errorf("agent offline")
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > logger.MaxLogPageEntries {
		limit = logger.MaxLogPageEntries
	}
	if followDuration < 0 {
		followDuration = 0
	}
	if followDuration > 10*time.Second {
		followDuration = 10 * time.Second
	}

	normalizedPkgs := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		p = strings.TrimSpace(p)
		if p == "" || p == "all" {
			normalizedPkgs = nil
			break
		}
		normalizedPkgs = append(normalizedPkgs, p)
	}

	sessionID := uuid.NewString()
	manager := instance.GetAgentLogManager()
	subscription, err := manager.Subscribe(agentID, sessionID)
	if err != nil {
		return nil, err
	}
	stopStreamOnExit := false
	defer func() {
		manager.StopIfCurrent(agentID, subscription)
		if stopStreamOnExit {
			stopAgentLogStream(instance, connector, sessionID)
		}
	}()

	historyOnly := followDuration == 0
	startupCtx, stopStartup := context.WithTimeout(ctx, 15*time.Second)
	defer stopStartup()
	_, err = rpc.CallAgentConnector(app.NewContext(startupCtx, instance), connector, pb.Event_EVENT_START_STREAM_LOG, &pb.StartSteamLogRequest{
		SessionId:   sessionID,
		Pkgs:        normalizedPkgs,
		Before:      strings.TrimSpace(before),
		Limit:       uint32(limit),
		HistoryOnly: historyOnly,
	})
	stopStreamOnExit = !errors.Is(err, defs.ErrConnectorSendNotAttempted)
	if err != nil {
		return nil, err
	}
	stopStartup()

	// Collect the initial history frame; when followDuration > 0, live-only agents
	// may omit the history frame and emit only live entries until the follow window expires.
	snapshot := &AgentLogSnapshot{
		AgentID: agentID,
		Entries: []logger.LogRecord{},
	}

	const maxFollowed = 200
	appendLiveFrame := func(frame string) {
		parsed := parseAgentLogFrame(frame)
		if parsed != nil {
			if parsed.Type == "history" {
				snapshot.Entries = parsed.Entries
				if snapshot.Entries == nil {
					snapshot.Entries = []logger.LogRecord{}
				}
				snapshot.Before = parsed.Before
				snapshot.HasMore = parsed.HasMore
				snapshot.Truncated = parsed.Truncated
				return
			}
			for _, e := range parsed.Entries {
				if len(snapshot.FollowedEntries) >= maxFollowed {
					break
				}
				snapshot.FollowedEntries = append(snapshot.FollowedEntries, e)
			}
			return
		}
		var rec logger.LogRecord
		if err := json.Unmarshal([]byte(frame), &rec); err == nil && (rec.Raw != "" || rec.ID != "") {
			snapshot.FollowedEntries = append(snapshot.FollowedEntries, rec)
		} else if strings.TrimSpace(frame) != "" {
			snapshot.FollowedEntries = append(snapshot.FollowedEntries, logger.LogRecord{Raw: frame})
		}
	}

	if followDuration == 0 {
		historyTimer := time.NewTimer(15 * time.Second)
		defer historyTimer.Stop()
		gotHistory := false
		for !gotHistory {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-connector.Done():
				return nil, fmt.Errorf("agent disconnected while fetching logs")
			case <-historyTimer.C:
				return nil, fmt.Errorf("timed out waiting for agent logs")
			case frame, ok := <-subscription.Logs():
				if !ok {
					gotHistory = true
					break
				}
				subscription.Received(frame)
				parsed := parseAgentLogFrame(frame)
				if parsed == nil {
					continue
				}
				if parsed.Type == "history" || len(parsed.Entries) > 0 || parsed.Before != "" || parsed.Truncated || !parsed.HasMore {
					snapshot.Entries = parsed.Entries
					if snapshot.Entries == nil {
						snapshot.Entries = []logger.LogRecord{}
					}
					snapshot.Before = parsed.Before
					snapshot.HasMore = parsed.HasMore
					snapshot.Truncated = parsed.Truncated
					gotHistory = true
				}
			case <-subscription.Done():
				gotHistory = true
			}
		}
		return snapshot, nil
	}

	followTimer := time.NewTimer(followDuration)
	defer followTimer.Stop()
	for len(snapshot.FollowedEntries) < maxFollowed {
		select {
		case <-ctx.Done():
			return snapshot, nil
		case <-connector.Done():
			return snapshot, nil
		case <-subscription.Done():
			return snapshot, nil
		case <-followTimer.C:
			return snapshot, nil
		case frame := <-subscription.Logs():
			subscription.Received(frame)
			appendLiveFrame(frame)
		}
	}

	return snapshot, nil
}

func parseAgentLogFrame(raw string) *logger.LogFrame {
	var frame logger.LogFrame
	if err := json.Unmarshal([]byte(raw), &frame); err != nil {
		return nil
	}
	if frame.Type == "history" || frame.Type == "log" || frame.Type == "live" {
		return &frame
	}
	return nil
}
