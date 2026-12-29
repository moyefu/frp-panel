package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
)

const (
	defaultProtocolVersion = "2025-03-26"
	maxMCPRequestBytes     = 4 << 20 // 4MB
)

var supportedProtocolVersions = []string{
	"2025-06-18",
	"2025-03-26",
	"2024-11-05",
}

// JSON-RPC 2.0 error codes.
const (
	rpcErrParseError     = -32700
	rpcErrInvalidRequest = -32600
	rpcErrMethodNotFound = -32601
	rpcErrInvalidParams  = -32602
	rpcErrInternalError  = -32603
)

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Server serves the stateless MCP Streamable HTTP endpoint (/mcp) on Master.
type Server struct {
	appInstance app.Application
	registry    *Registry
	terminals   *TerminalManager
}

// NewServer constructs a Master MCP server with all domain tools registered.
func NewServer(appInstance app.Application) *Server {
	s := &Server{
		appInstance: appInstance,
		registry:    newRegistry(),
		terminals:   newTerminalManager(appInstance),
	}
	registerOverviewTools(s.registry)
	registerAgentTools(s.registry)
	registerDebugTools(s.registry, s.terminals)
	registerFRPTools(s.registry)
	registerWorkerTools(s.registry)
	registerWGTools(s.registry)
	registerSystemTools(s.registry)
	return s
}

// Terminals returns the underlying terminal session manager (useful for tests/shutdown).
func (s *Server) Terminals() *TerminalManager { return s.terminals }

// Handler returns the Gin handler for POST/GET/DELETE /mcp.
func (s *Server) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet:
			c.Header("Allow", "POST, DELETE")
			c.Status(http.StatusMethodNotAllowed)
			return
		case http.MethodDelete:
			c.Status(http.StatusNoContent)
			return
		case http.MethodPost:
		default:
			c.Header("Allow", "POST, DELETE")
			c.Status(http.StatusMethodNotAllowed)
			return
		}

		rawToken, ok := c.Get(defs.MCPTokenContextKey)
		if !ok {
			c.JSON(http.StatusUnauthorized, jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &jsonRPCError{Code: -32001, Message: "unauthorized"},
			})
			return
		}
		token := rawToken.(models.APIToken)
		user := common.GetUserInfo(c)
		if user == nil || !user.Valid() {
			c.JSON(http.StatusUnauthorized, jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &jsonRPCError{Code: -32001, Message: "invalid user"},
			})
			return
		}

		body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxMCPRequestBytes+1))
		if err != nil {
			c.JSON(http.StatusBadRequest, jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &jsonRPCError{Code: rpcErrParseError, Message: "failed to read request body"},
			})
			return
		}
		if len(body) > maxMCPRequestBytes {
			c.JSON(http.StatusRequestEntityTooLarge, jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &jsonRPCError{Code: rpcErrInvalidRequest, Message: "request body too large"},
			})
			return
		}
		trimmed := strings.TrimSpace(string(body))
		if trimmed == "" {
			c.JSON(http.StatusBadRequest, jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &jsonRPCError{Code: rpcErrParseError, Message: "empty request body"},
			})
			return
		}

		appCtx := app.NewContext(context.WithValue(c.Request.Context(), defs.UserInfoKey, user), s.appInstance)

		// Batch JSON-RPC array.
		if strings.HasPrefix(trimmed, "[") {
			var reqs []jsonRPCRequest
			if err := json.Unmarshal([]byte(trimmed), &reqs); err != nil {
				c.JSON(http.StatusBadRequest, jsonRPCResponse{
					JSONRPC: "2.0",
					ID:      json.RawMessage("null"),
					Error:   &jsonRPCError{Code: rpcErrParseError, Message: "invalid JSON-RPC batch"},
				})
				return
			}
			if len(reqs) == 0 {
				c.JSON(http.StatusBadRequest, jsonRPCResponse{
					JSONRPC: "2.0",
					ID:      json.RawMessage("null"),
					Error:   &jsonRPCError{Code: rpcErrInvalidRequest, Message: "empty JSON-RPC batch"},
				})
				return
			}
			responses := make([]jsonRPCResponse, 0, len(reqs))
			for _, req := range reqs {
				if resp, hasResp := s.handleRequest(appCtx, token, user, req); hasResp {
					responses = append(responses, resp)
				}
			}
			if len(responses) == 0 {
				c.Status(http.StatusAccepted)
				return
			}
			c.JSON(http.StatusOK, responses)
			return
		}

		// Single JSON-RPC object.
		var req jsonRPCRequest
		if err := json.Unmarshal([]byte(trimmed), &req); err != nil {
			c.JSON(http.StatusBadRequest, jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &jsonRPCError{Code: rpcErrParseError, Message: "invalid JSON-RPC payload"},
			})
			return
		}
		resp, hasResp := s.handleRequest(appCtx, token, user, req)
		if !hasResp {
			c.Status(http.StatusAccepted)
			return
		}
		c.JSON(http.StatusOK, resp)
	}
}

func isNotification(req jsonRPCRequest) bool {
	return len(req.ID) == 0 || string(req.ID) == "null"
}

func (s *Server) handleRequest(ctx *app.Context, token models.APIToken, user models.UserInfo, req jsonRPCRequest) (jsonRPCResponse, bool) {
	if req.JSONRPC != "2.0" || req.Method == "" {
		id := req.ID
		if len(id) == 0 {
			id = json.RawMessage("null")
		}
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      id,
			Error:   &jsonRPCError{Code: rpcErrInvalidRequest, Message: "invalid JSON-RPC 2.0 request"},
		}, true
	}

	// Notifications do not receive a JSON-RPC response body.
	if strings.HasPrefix(req.Method, "notifications/") && isNotification(req) {
		return jsonRPCResponse{}, false
	}
	if isNotification(req) && req.Method != "initialize" && req.Method != "ping" {
		return jsonRPCResponse{}, false
	}

	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 {
			_ = json.Unmarshal(req.Params, &params)
		}
		version := defaultProtocolVersion
		for _, v := range supportedProtocolVersions {
			if params.ProtocolVersion == v {
				version = v
				break
			}
		}
		verInfo := conf.GetVersion()
		serverVersion := verInfo.GitVersion
		if serverVersion == "" {
			serverVersion = "dev"
		}
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": version,
				"capabilities": map[string]any{
					"tools": map[string]any{
						"listChanged": false,
					},
				},
				"serverInfo": map[string]any{
					"name":    "frp-panel-master",
					"version": serverVersion,
				},
				"instructions": "Operate and debug frp-panel Master resources. Start with get_platform_overview or list_agents to discover IDs. For node debugging use get_agent_logs (if authorized with agent_log:read) or exec_agent_command / open_agent_terminal (if authorized with agent_pty:write).",
			},
		}, true

	case "ping":
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{},
		}, true

	case "tools/list":
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": s.registry.ListVisible(token, user),
			},
		}, true

	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
			return jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &jsonRPCError{Code: rpcErrInvalidParams, Message: "tool name is required"},
			}, true
		}
		result, rpcErr := s.registry.Call(ctx, token, user, params.Name, params.Arguments)
		if rpcErr != nil {
			return jsonRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   rpcErr,
			}, true
		}
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  result,
		}, true

	default:
		return jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &jsonRPCError{Code: rpcErrMethodNotFound, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}, true
	}
}

func decodeArgs[T any](raw json.RawMessage) (T, error) {
	var args T
	if len(raw) == 0 || string(raw) == "null" {
		return args, nil
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return args, errors.New("invalid arguments: " + err.Error())
	}
	return args, nil
}
