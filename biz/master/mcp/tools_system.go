package mcp

import (
	"encoding/json"
	"fmt"

	"github.com/VaalaCat/frp-panel/biz/master/platform"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
)

func registerSystemTools(r *Registry) {
	r.Register(Tool{
		Name:        "get_system_runtime_config",
		Description: "Get Master runtime configuration and current Master self-upgrade status (admin only).",
		Scope:       "system:read",
		AdminOnly:   true,
		Annotations: readOnlyAnnotations("Get System Runtime Config"),
		InputSchema: objSchema(nil),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, _ json.RawMessage) (any, error) {
			return map[string]any{
				"runtime_config": protoToMap(platform.GetRuntimeConfigData(ctx.GetApp())),
				"master_upgrade": platform.GetMasterUpgradeStatusData(),
			}, nil
		},
	})

	r.Register(Tool{
		Name:        "update_system_runtime_config",
		Description: "Update Master runtime configuration such as client IP headers, agent release tag, and GeoIP DB URL (admin only).",
		Scope:       "system:write",
		AdminOnly:   true,
		Annotations: writeAnnotations("Update System Runtime Config", false),
		InputSchema: objSchema(map[string]any{
			"client_ip_headers": arrStrProp("Trusted client IP header names"),
			"agent_release_tag": strProp("Default agent release tag"),
			"geoip_db_url":      strProp("Optional GeoIP database download URL"),
		}),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.UpdateRuntimeConfigRequest](args)
			if err != nil {
				return nil, err
			}
			resp, _, err := platform.UpdateRuntimeConfigData(ctx, req)
			return resp, err
		},
	})

	r.Register(Tool{
		Name:        "upgrade_master",
		Description: "Trigger Master self-upgrade for host-deployed Master instances (admin only; rejected in containers).",
		Scope:       "system:write",
		AdminOnly:   true,
		Annotations: writeAnnotations("Upgrade Master", true),
		InputSchema: objSchema(map[string]any{
			"version":          strProp("Target release version or latest"),
			"download_url":     strProp("Optional direct download URL"),
			"github_proxy":     strProp("Optional GitHub proxy URL"),
			"use_github_proxy": boolProp("Use GitHub proxy (default true)"),
			"http_proxy":       strProp("Optional HTTP proxy URL"),
			"backup":           boolProp("Backup existing binary (default true)"),
			"service_name":     strProp("Optional system service name"),
			"restart_service":  boolProp("Restart system service after replacement"),
		}),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[platform.MasterUpgradeInput](args)
			if err != nil {
				return nil, err
			}
			body, _, err := platform.TriggerMasterUpgradeData(ctx, in)
			if err != nil {
				return nil, fmt.Errorf("master upgrade failed: %w", err)
			}
			return body, nil
		},
	})
}
