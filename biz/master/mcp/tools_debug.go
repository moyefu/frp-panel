package mcp

import (
	"encoding/json"
	"time"

	"github.com/VaalaCat/frp-panel/biz/master/streamlog"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
)

func registerDebugTools(r *Registry, terminals *TerminalManager) {
	// Agent log snapshot tool (agent_log:read)
	r.Register(Tool{
		Name:        "get_agent_logs",
		Description: "Fetch paginated historical logs from an online Agent node, with optional package filter and short live follow window.",
		Scope:       "agent_log:read",
		Annotations: readOnlyAnnotations("Get Agent Logs"),
		InputSchema: objSchema(map[string]any{
			"agent_id":  strProp("Agent ID"),
			"pkgs":      arrStrProp("Optional package filter list (e.g. [\"frpc\", \"wg\"]); omit or pass [\"all\"] for all packages"),
			"limit":     intProp("Max log entries to return (default 100, max 200)"),
			"before":    strProp("Optional pagination cursor returned by a previous call to fetch older logs"),
			"follow_ms": intProp("Optional live follow window in milliseconds (0-10000, default 0 for history snapshot only)"),
		}, "agent_id"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				AgentID  string   `json:"agent_id"`
				Pkgs     []string `json:"pkgs"`
				Limit    int      `json:"limit"`
				Before   string   `json:"before"`
				FollowMs int      `json:"follow_ms"`
			}](args)
			if err != nil {
				return nil, err
			}
			return streamlog.FetchAgentLogs(ctx, in.AgentID, in.Pkgs, in.Before, in.Limit, time.Duration(in.FollowMs)*time.Millisecond)
		},
	})

	// Agent interactive PTY & command execution tools (agent_pty:write)
	r.Register(Tool{
		Name:        "open_agent_terminal",
		Description: "Open a persistent interactive PTY terminal session on an online Agent node and return session_id with initial shell output.",
		Scope:       "agent_pty:write",
		Annotations: writeAnnotations("Open Agent Terminal", true),
		InputSchema: objSchema(map[string]any{
			"agent_id":   strProp("Agent ID"),
			"width":      intProp("Terminal columns (default 120)"),
			"height":     intProp("Terminal rows (default 36)"),
			"wait_ms":    intProp("Wait up to this many ms for initial prompt (default 800)"),
			"strip_ansi": boolProp("Strip ANSI escape codes from output (default true)"),
		}, "agent_id"),
		Handler: func(ctx *app.Context, user models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				AgentID   string `json:"agent_id"`
				Width     int    `json:"width"`
				Height    int    `json:"height"`
				WaitMs    int    `json:"wait_ms"`
				StripANSI *bool  `json:"strip_ansi"`
			}](args)
			if err != nil {
				return nil, err
			}
			strip := true
			if in.StripANSI != nil {
				strip = *in.StripANSI
			}
			return terminals.Open(ctx, user, in.AgentID, in.Width, in.Height, in.WaitMs, strip)
		},
	})

	r.Register(Tool{
		Name:        "write_agent_terminal",
		Description: "Send input (command text or control sequences like \\n or \\u0003) to an active PTY session and return collected output.",
		Scope:       "agent_pty:write",
		Annotations: writeAnnotations("Write Agent Terminal", true),
		InputSchema: objSchema(map[string]any{
			"session_id": strProp("Terminal session ID from open_agent_terminal"),
			"input":      strProp("Raw input string to write (include \\r or \\r\\n to submit a command)"),
			"width":      intProp("Optional resize width"),
			"height":     intProp("Optional resize height"),
			"wait_ms":    intProp("Max wait for output in ms (default 2000, max 60000)"),
			"idle_ms":    intProp("Return early after output is quiet for this many ms (default 300)"),
			"max_bytes":  intProp("Max output bytes to return (default 65536)"),
			"strip_ansi": boolProp("Strip ANSI escape codes (default true)"),
		}, "session_id", "input"),
		Handler: func(ctx *app.Context, user models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				SessionID string `json:"session_id"`
				Input     string `json:"input"`
				Width     int    `json:"width"`
				Height    int    `json:"height"`
				WaitMs    int    `json:"wait_ms"`
				IdleMs    int    `json:"idle_ms"`
				MaxBytes  int    `json:"max_bytes"`
				StripANSI *bool  `json:"strip_ansi"`
			}](args)
			if err != nil {
				return nil, err
			}
			strip := true
			if in.StripANSI != nil {
				strip = *in.StripANSI
			}
			return terminals.WriteAndRead(ctx, user, in.SessionID, in.Input, in.Width, in.Height, in.WaitMs, in.IdleMs, in.MaxBytes, strip)
		},
	})

	r.Register(Tool{
		Name:        "read_agent_terminal",
		Description: "Read newly buffered output from an active PTY session.",
		Scope:       "agent_pty:write",
		Annotations: writeAnnotations("Read Agent Terminal", false),
		InputSchema: objSchema(map[string]any{
			"session_id": strProp("Terminal session ID"),
			"wait_ms":    intProp("Optional wait in ms for new output (default 0, max 60000)"),
			"max_bytes":  intProp("Max output bytes to return (default 65536)"),
			"strip_ansi": boolProp("Strip ANSI escape codes (default true)"),
		}, "session_id"),
		Handler: func(ctx *app.Context, user models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				SessionID string `json:"session_id"`
				WaitMs    int    `json:"wait_ms"`
				MaxBytes  int    `json:"max_bytes"`
				StripANSI *bool  `json:"strip_ansi"`
			}](args)
			if err != nil {
				return nil, err
			}
			strip := true
			if in.StripANSI != nil {
				strip = *in.StripANSI
			}
			return terminals.Read(ctx, user, in.SessionID, in.WaitMs, in.MaxBytes, strip)
		},
	})

	r.Register(Tool{
		Name:        "list_agent_terminals",
		Description: "List active MCP terminal sessions owned by the current user.",
		Scope:       "agent_pty:write",
		Annotations: readOnlyAnnotations("List Agent Terminals"),
		InputSchema: objSchema(nil),
		Handler: func(_ *app.Context, user models.UserInfo, _ models.APIToken, _ json.RawMessage) (any, error) {
			return map[string]any{"sessions": terminals.List(user)}, nil
		},
	})

	r.Register(Tool{
		Name:        "close_agent_terminal",
		Description: "Close an active PTY terminal session and release resources on the Agent.",
		Scope:       "agent_pty:write",
		Annotations: writeAnnotations("Close Agent Terminal", false),
		InputSchema: objSchema(map[string]any{
			"session_id": strProp("Terminal session ID"),
		}, "session_id"),
		Handler: func(_ *app.Context, user models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				SessionID string `json:"session_id"`
			}](args)
			if err != nil {
				return nil, err
			}
			if err := terminals.Close(user, in.SessionID); err != nil {
				return nil, err
			}
			return map[string]any{"closed": true, "session_id": in.SessionID}, nil
		},
	})

	r.Register(Tool{
		Name:        "exec_agent_command",
		Description: "Execute a single shell command on an online Agent via a temporary PTY session, return collected output, and automatically close the session.",
		Scope:       "agent_pty:write",
		Annotations: writeAnnotations("Execute Agent Command", true),
		InputSchema: objSchema(map[string]any{
			"agent_id":   strProp("Agent ID"),
			"command":    strProp("Shell command to execute"),
			"timeout_ms": intProp("Max execution wait in ms (default 15000, max 60000)"),
			"idle_ms":    intProp("Stop waiting once output is quiet for this many ms (default 600)"),
			"max_bytes":  intProp("Max output bytes to return (default 65536)"),
			"strip_ansi": boolProp("Strip ANSI escape codes (default true)"),
		}, "agent_id", "command"),
		Handler: func(ctx *app.Context, user models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				AgentID   string `json:"agent_id"`
				Command   string `json:"command"`
				TimeoutMs int    `json:"timeout_ms"`
				IdleMs    int    `json:"idle_ms"`
				MaxBytes  int    `json:"max_bytes"`
				StripANSI *bool  `json:"strip_ansi"`
			}](args)
			if err != nil {
				return nil, err
			}
			strip := true
			if in.StripANSI != nil {
				strip = *in.StripANSI
			}
			return terminals.ExecOneShot(ctx, user, in.AgentID, in.Command, in.TimeoutMs, in.IdleMs, in.MaxBytes, strip)
		},
	})
}
