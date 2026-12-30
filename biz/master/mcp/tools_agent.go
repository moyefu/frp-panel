package mcp

import (
	"encoding/json"
	"fmt"

	"github.com/VaalaCat/frp-panel/biz/master/agent"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
)

func registerAgentTools(r *Registry) {
	r.Register(Tool{
		Name:        "list_agents",
		Description: "List managed Agent nodes with pagination and keyword filtering.",
		Scope:       "agent:read",
		Annotations: readOnlyAnnotations("List Agents"),
		InputSchema: objSchema(map[string]any{
			"page":           intProp("Page number (default 1)"),
			"page_size":      intProp("Page size (default 20)"),
			"keyword":        strProp("Optional name/ID filter"),
			"include_hidden": boolProp("Include hidden ephemeral agents"),
		}),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.ListAgentsRequest](args)
			if err != nil {
				return nil, err
			}
			return agent.ListAgents(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "get_agent",
		Description: "Get Agent details and optionally live connection status (ping latency & version).",
		Scope:       "agent:read",
		Annotations: readOnlyAnnotations("Get Agent"),
		InputSchema: objSchema(map[string]any{
			"agent_id":       strProp("Agent ID"),
			"include_status": boolProp("Also query live ping/latency/version status from the online agent"),
		}, "agent_id"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				AgentID       string `json:"agent_id"`
				IncludeStatus bool   `json:"include_status"`
			}](args)
			if err != nil {
				return nil, err
			}
			req := &pb.GetAgentRequest{AgentId: in.AgentID}
			info, err := agent.GetAgent(ctx, req)
			if err != nil {
				return nil, err
			}
			if !in.IncludeStatus {
				return info, nil
			}
			out := map[string]any{"agent": protoToMap(info)}
			if st, err := agent.GetAgentStatus(ctx, req); err == nil {
				out["status"] = protoToMap(st)
			} else {
				out["status_error"] = err.Error()
			}
			return out, nil
		},
	})

	r.Register(Tool{
		Name:        "get_agent_metrics",
		Description: "Get recent CPU/memory/disk/network metrics samples for an Agent node.",
		Scope:       "agent:read",
		Annotations: readOnlyAnnotations("Get Agent Metrics"),
		InputSchema: objSchema(map[string]any{
			"agent_id": strProp("Agent ID"),
		}, "agent_id"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.GetAgentRequest](args)
			if err != nil {
				return nil, err
			}
			return agent.GetAgentMetrics(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "get_agent_upgrade_info",
		Description: "Query available Agent release versions or recent OTA upgrade/install progress for specific agents.",
		Scope:       "agent:read",
		Annotations: readOnlyAnnotations("Get Agent Upgrade Info"),
		InputSchema: objSchema(map[string]any{
			"action":    enumProp("Action to run", "releases", "status"),
			"agent_ids": arrStrProp("Agent IDs (required when action=status)"),
			"refresh":   boolProp("Force refresh GitHub releases cache (action=releases)"),
		}, "action"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action   string   `json:"action"`
				AgentIDs []string `json:"agent_ids"`
				Refresh  bool     `json:"refresh"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "releases":
				return agent.GetAgentReleasesData(ctx, in.Refresh)
			case "status":
				body, _, err := agent.GetAgentUpgradeStatusData(ctx, in.AgentIDs)
				return body, err
			default:
				return nil, fmt.Errorf("unsupported action %q; expected releases or status", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "create_agent",
		Description: "Create a new Agent node record and return its ID and secret.",
		Scope:       "agent:write",
		Annotations: writeAnnotations("Create Agent", false),
		InputSchema: objSchema(map[string]any{
			"name":          strProp("Display name of the agent"),
			"ephemeral":     boolProp("Mark agent as ephemeral"),
			"reuse_by_name": boolProp("Reuse existing agent with identical name"),
		}, "name"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.CreateAgentRequest](args)
			if err != nil {
				return nil, err
			}
			return agent.CreateAgent(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "update_agent",
		Description: "Rename an Agent node using optimistic concurrency (expected version).",
		Scope:       "agent:write",
		Annotations: writeAnnotations("Update Agent", false),
		InputSchema: objSchema(map[string]any{
			"agent_id": strProp("Agent ID"),
			"name":     strProp("New display name"),
			"version":  intProp("Current agent version for optimistic locking"),
		}, "agent_id", "name", "version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.AgentInfo](args)
			if err != nil {
				return nil, err
			}
			return agent.UpdateAgent(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "control_agent",
		Description: "Control an Agent lifecycle, upgrade prompt mute state, or remote component installation: start, stop, upgrade, ignore_upgrade, install_workerd, or install_wireguard.",
		Scope:       "agent:write",
		Annotations: writeAnnotations("Control Agent", true),
		InputSchema: objSchema(map[string]any{
			"action":           enumProp("Operation to execute", "start", "stop", "upgrade", "ignore_upgrade", "install_workerd", "install_wireguard"),
			"agent_id":         strProp("Agent ID (for start/stop/ignore_upgrade/install_workerd/install_wireguard)"),
			"expected_version": intProp("Current agent version (for start/stop)"),
			"agent_ids":        arrStrProp("Agent IDs (for upgrade)"),
			"version":          strProp("Target release version (for upgrade/ignore_upgrade; empty string clears ignore)"),
			"download_url":     strProp("Optional download URL override"),
			"github_proxy":     strProp("Optional GitHub proxy URL"),
			"http_proxy":       strProp("Optional HTTP proxy URL"),
		}, "action"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action          string    `json:"action"`
				AgentID         string    `json:"agent_id"`
				ExpectedVersion flexInt64 `json:"expected_version"`
				AgentIDs        []string  `json:"agent_ids"`
				Version         *string   `json:"version"`
				DownloadURL     *string   `json:"download_url"`
				GithubProxy     *string   `json:"github_proxy"`
				HTTPProxy       *string   `json:"http_proxy"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "start":
				return agent.StartAgent(ctx, &pb.StartAgentRequest{AgentId: in.AgentID, ExpectedVersion: int64(in.ExpectedVersion)})
			case "stop":
				return agent.StopAgent(ctx, &pb.StopAgentRequest{AgentId: in.AgentID, ExpectedVersion: int64(in.ExpectedVersion)})
			case "upgrade":
				return agent.UpgradeAgent(ctx, &pb.UpgradeAgentRequest{
					AgentIds:    in.AgentIDs,
					Version:     in.Version,
					DownloadUrl: in.DownloadURL,
					GithubProxy: in.GithubProxy,
					HttpProxy:   in.HTTPProxy,
				})
			case "ignore_upgrade":
				ver := ""
				if in.Version != nil {
					ver = *in.Version
				}
				body, _, err := agent.SetAgentUpgradeIgnoreData(ctx, in.AgentID, ver)
				return body, err
			case "install_workerd":
				dl := ""
				if in.DownloadURL != nil {
					dl = *in.DownloadURL
				}
				return agent.InstallAgentWorkerd(ctx, &pb.InstallAgentWorkerdRequest{AgentId: in.AgentID, DownloadUrl: dl})
			case "install_wireguard":
				dl, hp := "", ""
				if in.DownloadURL != nil {
					dl = *in.DownloadURL
				}
				if in.HTTPProxy != nil {
					hp = *in.HTTPProxy
				}
				body, _, err := agent.InstallAgentWireGuardData(ctx, in.AgentID, dl, hp)
				return body, err
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "delete_agent",
		Description: "Delete an Agent node record permanently.",
		Scope:       "agent:write",
		Annotations: writeAnnotations("Delete Agent", true),
		InputSchema: objSchema(map[string]any{
			"agent_id":         strProp("Agent ID"),
			"expected_version": intProp("Current agent version"),
		}, "agent_id", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.DeleteAgentRequest](args)
			if err != nil {
				return nil, err
			}
			return agent.DeleteAgent(ctx, req)
		},
	})
}
