package mcp

import (
	"encoding/json"
	"fmt"

	frpclient "github.com/VaalaCat/frp-panel/biz/master/frp/client"
	frpproxy "github.com/VaalaCat/frp-panel/biz/master/frp/client/proxy"
	frpvisitor "github.com/VaalaCat/frp-panel/biz/master/frp/client/visitor"
	frpserver "github.com/VaalaCat/frp-panel/biz/master/frp/server"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
)

func registerFRPTools(r *Registry) {
	registerFRPServerTools(r)
	registerFRPClientTools(r)
	registerFRPProxyTools(r)
	registerFRPVisitorTools(r)
}

func registerFRPServerTools(r *Registry) {
	r.Register(Tool{
		Name:        "list_frp_servers",
		Description: "List FRP server (gateway) instances with pagination and optional agent/external filters.",
		Scope:       "frp_server:read",
		Annotations: readOnlyAnnotations("List FRP Servers"),
		InputSchema: objSchema(map[string]any{
			"page":      intProp("Page number"),
			"page_size": intProp("Page size"),
			"keyword":   strProp("Optional keyword filter"),
			"agent_ids": arrStrProp("Filter by agent IDs"),
			"external":  boolProp("Filter external gateways"),
		}),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.ListFRPServersRequest](args)
			if err != nil {
				return nil, err
			}
			return frpserver.ListFRPServers(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "get_frp_server",
		Description: "Get FRP server details and optionally its live runtime status.",
		Scope:       "frp_server:read",
		Annotations: readOnlyAnnotations("Get FRP Server"),
		InputSchema: objSchema(map[string]any{
			"frp_server_id":   strProp("FRP server ID"),
			"include_runtime": boolProp("Include live runtime status"),
		}, "frp_server_id"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				FRPServerID    string `json:"frp_server_id"`
				IncludeRuntime bool   `json:"include_runtime"`
			}](args)
			if err != nil {
				return nil, err
			}
			info, err := frpserver.GetFRPServer(ctx, &pb.GetFRPServerRequest{FrpServerId: in.FRPServerID})
			if err != nil {
				return nil, err
			}
			if !in.IncludeRuntime {
				return info, nil
			}
			out := map[string]any{"server": protoToMap(info)}
			if rt, err := frpserver.GetFRPServerRuntime(ctx, &pb.GetFRPServerRuntimeRequest{FrpServerId: in.FRPServerID}); err == nil {
				out["runtime"] = protoToMap(rt)
			} else {
				out["runtime_error"] = err.Error()
			}
			return out, nil
		},
	})

	r.Register(Tool{
		Name:        "preview_frp_server_config",
		Description: "Validate raw FRP server config, build full server config text, or preview mode conversion.",
		Scope:       "frp_server:read",
		Annotations: readOnlyAnnotations("Preview FRP Server Config"),
		InputSchema: objSchema(map[string]any{
			"action":           enumProp("Operation", "validate", "build", "preview_convert"),
			"frp_server_id":    strProp("FRP server ID (for build/preview_convert)"),
			"expected_version": intProp("Current version (for preview_convert)"),
			"target_mode":      strProp("Target FRPConfigMode enum name (for preview_convert)"),
			"raw_config":       strProp("Base64-encoded raw config bytes (for validate)"),
			"config_format":    strProp("Source FRPConfigFormat enum name"),
			"target_format":    strProp("Target FRPConfigFormat enum name"),
		}, "action"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "validate":
				req, err := unmarshalProtoArgs[pb.ValidateFRPServerRawConfigRequest](args)
				if err != nil {
					return nil, err
				}
				return frpserver.ValidateFRPServerRawConfig(ctx, req)
			case "build":
				req, err := unmarshalProtoArgs[pb.BuildFRPServerConfigRequest](args)
				if err != nil {
					return nil, err
				}
				return frpserver.BuildFRPServerConfig(ctx, req)
			case "preview_convert":
				req, err := unmarshalProtoArgs[pb.PreviewFRPServerConfigConversionRequest](args)
				if err != nil {
					return nil, err
				}
				return frpserver.PreviewFRPServerConfigConversion(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "get_frp_traffic_history",
		Description: "Query historical FRP traffic samples for an FRP server and optional client/proxy filter.",
		Scope:       "frp_server:read",
		Annotations: readOnlyAnnotations("Get FRP Traffic History"),
		InputSchema: objSchema(map[string]any{
			"frp_server_id":      strProp("FRP server ID"),
			"proxy_name":         strProp("Optional proxy name"),
			"start_day":          strProp("Start date (YYYY-MM-DD)"),
			"end_day":            strProp("End date (YYYY-MM-DD)"),
			"page":               intProp("Page number"),
			"page_size":          intProp("Page size"),
			"frp_client_id":      strProp("Optional FRP client ID"),
			"frp_client_proxy_id": strProp("Optional FRP client proxy ID"),
		}, "frp_server_id"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.GetFRPTrafficRequest](args)
			if err != nil {
				return nil, err
			}
			return frpserver.GetFRPTraffic(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "create_frp_server",
		Description: "Create a new FRP server (gateway) instance using protobuf-JSON fields of CreateFRPServerRequest.",
		Scope:       "frp_server:write",
		Annotations: writeAnnotations("Create FRP Server", false),
		InputSchema: objSchema(map[string]any{
			"name":               strProp("Gateway name"),
			"agent_id":           strProp("Optional host agent ID"),
			"raw_config":         strProp("Base64-encoded raw config"),
			"config_format":      strProp("FRPConfigFormat enum name"),
			"desired_state":      strProp("FRPDesiredState enum name"),
			"config_mode":        strProp("FRPConfigMode enum name"),
			"server_config_json": strProp("Base64-encoded JSON server config"),
			"platform_auth":      boolProp("Enable platform auth"),
			"connect_urls":       arrStrProp("Gateway connect URLs"),
			"access_hosts":       arrStrProp("Gateway public access hosts"),
		}, "name"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.CreateFRPServerRequest](args)
			if err != nil {
				return nil, err
			}
			return frpserver.CreateFRPServer(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "update_frp_server",
		Description: "Update an FRP server (action: update, structured_config, or convert).",
		Scope:       "frp_server:write",
		Annotations: writeAnnotations("Update FRP Server", false),
		InputSchema: objSchema(map[string]any{
			"action":             enumProp("Operation", "update", "structured_config", "convert"),
			"frp_server_id":      strProp("FRP server ID"),
			"expected_version":   intProp("Current version"),
			"name":               strProp("Optional new name"),
			"raw_config":         strProp("Optional base64-encoded raw config"),
			"config_format":      strProp("Optional FRPConfigFormat"),
			"desired_state":      strProp("Optional FRPDesiredState"),
			"agent_id":           strProp("Optional host agent ID"),
			"platform_auth":      boolProp("Optional platform auth flag"),
			"server_config_json": strProp("Optional base64-encoded structured JSON config"),
			"config_mode":        strProp("Optional FRPConfigMode"),
			"target_mode":        strProp("Target FRPConfigMode (for convert)"),
		}, "action", "frp_server_id", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "update":
				req, err := unmarshalProtoArgs[pb.UpdateFRPServerRequest](args)
				if err != nil {
					return nil, err
				}
				return frpserver.UpdateFRPServer(ctx, req)
			case "structured_config":
				req, err := unmarshalProtoArgs[pb.UpdateFRPServerStructuredConfigRequest](args)
				if err != nil {
					return nil, err
				}
				return frpserver.UpdateFRPServerStructuredConfig(ctx, req)
			case "convert":
				req, err := unmarshalProtoArgs[pb.ConvertFRPServerConfigModeRequest](args)
				if err != nil {
					return nil, err
				}
				return frpserver.ConvertFRPServerConfigMode(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "delete_frp_server",
		Description: "Delete an FRP server (gateway) instance.",
		Scope:       "frp_server:write",
		Annotations: writeAnnotations("Delete FRP Server", true),
		InputSchema: objSchema(map[string]any{
			"frp_server_id":    strProp("FRP server ID"),
			"expected_version": intProp("Current version"),
		}, "frp_server_id", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.DeleteFRPServerRequest](args)
			if err != nil {
				return nil, err
			}
			return frpserver.DeleteFRPServer(ctx, req)
		},
	})
}

func registerFRPClientTools(r *Registry) {
	r.Register(Tool{
		Name:        "list_frp_clients",
		Description: "List FRP client (connector) instances with pagination and optional filters.",
		Scope:       "frp_client:read",
		Annotations: readOnlyAnnotations("List FRP Clients"),
		InputSchema: objSchema(map[string]any{
			"page":           intProp("Page number"),
			"page_size":      intProp("Page size"),
			"keyword":        strProp("Optional keyword filter"),
			"agent_ids":      arrStrProp("Filter by agent IDs"),
			"frp_server_ids": arrStrProp("Filter by FRP server IDs"),
		}),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.ListFRPClientsRequest](args)
			if err != nil {
				return nil, err
			}
			return frpclient.ListFRPClients(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "get_frp_client",
		Description: "Get FRP client details and optionally live runtime status including proxy states.",
		Scope:       "frp_client:read",
		Annotations: readOnlyAnnotations("Get FRP Client"),
		InputSchema: objSchema(map[string]any{
			"frp_client_id":   strProp("FRP client ID"),
			"include_runtime": boolProp("Include live runtime status"),
		}, "frp_client_id"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				FRPClientID    string `json:"frp_client_id"`
				IncludeRuntime bool   `json:"include_runtime"`
			}](args)
			if err != nil {
				return nil, err
			}
			info, err := frpclient.GetFRPClient(ctx, &pb.GetFRPClientRequest{FrpClientId: in.FRPClientID})
			if err != nil {
				return nil, err
			}
			if !in.IncludeRuntime {
				return info, nil
			}
			out := map[string]any{"client": protoToMap(info)}
			if rt, err := frpclient.GetFRPClientRuntime(ctx, &pb.GetFRPClientRuntimeRequest{FrpClientId: in.FRPClientID}); err == nil {
				out["runtime"] = protoToMap(rt)
			} else {
				out["runtime_error"] = err.Error()
			}
			return out, nil
		},
	})

	r.Register(Tool{
		Name:        "preview_frp_client_config",
		Description: "Validate raw FRP client config, build full client config text, or preview mode conversion.",
		Scope:       "frp_client:read",
		Annotations: readOnlyAnnotations("Preview FRP Client Config"),
		InputSchema: objSchema(map[string]any{
			"action":           enumProp("Operation", "validate", "build", "preview_convert"),
			"frp_client_id":    strProp("FRP client ID (for build/preview_convert)"),
			"expected_version": intProp("Current version (for preview_convert)"),
			"target_mode":      strProp("Target FRPConfigMode enum name (for preview_convert)"),
			"raw_config":       strProp("Base64-encoded raw config bytes (for validate)"),
		}, "action"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "validate":
				req, err := unmarshalProtoArgs[pb.ValidateFRPClientRawConfigRequest](args)
				if err != nil {
					return nil, err
				}
				return frpclient.ValidateFRPClientRawConfig(ctx, req)
			case "build":
				req, err := unmarshalProtoArgs[pb.BuildFRPClientConfigRequest](args)
				if err != nil {
					return nil, err
				}
				return frpclient.BuildFRPClientConfig(ctx, req)
			case "preview_convert":
				req, err := unmarshalProtoArgs[pb.PreviewFRPClientConfigConversionRequest](args)
				if err != nil {
					return nil, err
				}
				return frpclient.PreviewFRPClientConfigConversion(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "create_frp_client",
		Description: "Create a new FRP client (connector) instance.",
		Scope:       "frp_client:write",
		Annotations: writeAnnotations("Create FRP Client", false),
		InputSchema: objSchema(map[string]any{
			"name":               strProp("Connector name"),
			"agent_id":           strProp("Optional host agent ID"),
			"frp_server_id":      strProp("Optional gateway ID"),
			"server_connect_url": strProp("Optional gateway connect URL"),
			"raw_config":         strProp("Base64-encoded raw config"),
			"config_format":      strProp("FRPConfigFormat enum name"),
			"desired_state":      strProp("FRPDesiredState enum name"),
			"config_mode":        strProp("FRPConfigMode enum name"),
			"common_config_json": strProp("Base64-encoded JSON common config"),
		}, "name"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.CreateFRPClientRequest](args)
			if err != nil {
				return nil, err
			}
			return frpclient.CreateFRPClient(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "update_frp_client",
		Description: "Update an FRP client (action: update, common_config, or convert).",
		Scope:       "frp_client:write",
		Annotations: writeAnnotations("Update FRP Client", false),
		InputSchema: objSchema(map[string]any{
			"action":             enumProp("Operation", "update", "common_config", "convert"),
			"frp_client_id":      strProp("FRP client ID"),
			"expected_version":   intProp("Current version"),
			"name":               strProp("Optional new name"),
			"agent_id":           strProp("Optional host agent ID"),
			"frp_server_id":      strProp("Optional gateway ID"),
			"server_connect_url": strProp("Optional gateway connect URL"),
			"raw_config":         strProp("Optional base64-encoded raw config"),
			"config_format":      strProp("Optional FRPConfigFormat"),
			"desired_state":      strProp("Optional FRPDesiredState"),
			"common_config_json": strProp("Optional base64-encoded JSON common config"),
			"target_mode":        strProp("Target FRPConfigMode (for convert)"),
		}, "action", "frp_client_id", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "update":
				req, err := unmarshalProtoArgs[pb.UpdateFRPClientRequest](args)
				if err != nil {
					return nil, err
				}
				return frpclient.UpdateFRPClient(ctx, req)
			case "common_config":
				req, err := unmarshalProtoArgs[pb.UpdateFRPClientCommonConfigRequest](args)
				if err != nil {
					return nil, err
				}
				return frpclient.UpdateFRPClientCommonConfig(ctx, req)
			case "convert":
				req, err := unmarshalProtoArgs[pb.ConvertFRPClientConfigModeRequest](args)
				if err != nil {
					return nil, err
				}
				return frpclient.ConvertFRPClientConfigMode(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "delete_frp_client",
		Description: "Delete an FRP client (connector) instance.",
		Scope:       "frp_client:write",
		Annotations: writeAnnotations("Delete FRP Client", true),
		InputSchema: objSchema(map[string]any{
			"frp_client_id":    strProp("FRP client ID"),
			"expected_version": intProp("Current version"),
		}, "frp_client_id", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.DeleteFRPClientRequest](args)
			if err != nil {
				return nil, err
			}
			return frpclient.DeleteFRPClient(ctx, req)
		},
	})
}

func registerFRPProxyTools(r *Registry) {
	r.Register(Tool{
		Name:        "list_frp_proxies",
		Description: "List FRP tunnel proxies across all connectors or filtered by client, agent, server, worker, or type.",
		Scope:       "frp_proxy:read",
		Annotations: readOnlyAnnotations("List FRP Proxies"),
		InputSchema: objSchema(map[string]any{
			"frp_client_id":  strProp("Optional FRP client ID"),
			"agent_ids":      arrStrProp("Optional agent ID filter"),
			"frp_server_ids": arrStrProp("Optional FRP server ID filter"),
			"worker_id":      strProp("Optional worker ID filter"),
			"proxy_type":     strProp("Optional proxy type (tcp/udp/http/https/stcp/xtcp/sudp/tcpmux)"),
			"keyword":        strProp("Optional keyword filter"),
			"service_only":   boolProp("Only include service proxies"),
			"page":           intProp("Page number"),
			"page_size":      intProp("Page size"),
		}),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.ListFRPClientProxiesRequest](args)
			if err != nil {
				return nil, err
			}
			return frpproxy.ListFRPClientProxies(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "get_frp_proxy",
		Description: "Get FRP proxy details, or validate/preview raw proxy configuration.",
		Scope:       "frp_proxy:read",
		Annotations: readOnlyAnnotations("Get FRP Proxy"),
		InputSchema: objSchema(map[string]any{
			"action":              enumProp("Operation (default get)", "get", "validate", "preview"),
			"frp_client_id":       strProp("FRP client ID (for get)"),
			"frp_client_proxy_id": strProp("FRP client proxy ID (for get)"),
			"raw_config":          strProp("Base64-encoded raw proxy config (for validate/preview)"),
			"config_format":       strProp("FRPConfigFormat (for validate/preview)"),
			"target_format":       strProp("Target FRPConfigFormat (for preview)"),
			"form_patch_json":     strProp("Base64-encoded form patch JSON (for preview)"),
		}),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "", "get":
				req, err := unmarshalProtoArgs[pb.GetFRPClientProxyRequest](args)
				if err != nil {
					return nil, err
				}
				return frpproxy.GetFRPClientProxy(ctx, req)
			case "validate":
				req, err := unmarshalProtoArgs[pb.ValidateFRPClientProxyRawConfigRequest](args)
				if err != nil {
					return nil, err
				}
				return frpproxy.ValidateFRPClientProxyRawConfig(ctx, req)
			case "preview":
				req, err := unmarshalProtoArgs[pb.PreviewFRPClientProxyConfigRequest](args)
				if err != nil {
					return nil, err
				}
				return frpproxy.PreviewFRPClientProxyConfig(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "create_frp_proxy",
		Description: "Create an FRP tunnel proxy (service) under an FRP client.",
		Scope:       "frp_proxy:write",
		Annotations: writeAnnotations("Create FRP Proxy", false),
		InputSchema: objSchema(map[string]any{
			"frp_client_id":      strProp("FRP client ID"),
			"expected_version":   intProp("Current client version"),
			"typed_config_json":  strProp("Base64-encoded typed proxy config JSON"),
			"raw_config":         strProp("Base64-encoded raw proxy config"),
			"config_format":      strProp("FRPConfigFormat"),
			"agent_id":           strProp("Optional agent ID (for auto connector)"),
			"frp_server_id":      strProp("Optional gateway ID"),
			"server_connect_url": strProp("Optional gateway connect URL"),
			"public_url":         strProp("Optional public URL metadata"),
			"worker_id":          strProp("Optional worker ID"),
		}),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.CreateFRPClientProxyRequest](args)
			if err != nil {
				return nil, err
			}
			return frpproxy.CreateFRPClientProxy(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "update_frp_proxy",
		Description: "Update an FRP tunnel proxy configuration or start/stop it via the stopped field.",
		Scope:       "frp_proxy:write",
		Annotations: writeAnnotations("Update FRP Proxy", false),
		InputSchema: objSchema(map[string]any{
			"frp_client_id":       strProp("FRP client ID"),
			"frp_client_proxy_id": strProp("FRP client proxy ID"),
			"expected_version":    intProp("Current client version"),
			"stopped":             boolProp("Set true to stop proxy, false to start"),
			"typed_config_json":   strProp("Optional base64-encoded typed proxy config JSON"),
			"raw_config":          strProp("Optional base64-encoded raw proxy config"),
			"config_format":       strProp("Optional FRPConfigFormat"),
			"agent_id":            strProp("Optional agent ID"),
			"frp_server_id":       strProp("Optional gateway ID"),
			"server_connect_url":  strProp("Optional gateway connect URL"),
			"public_url":          strProp("Optional public URL metadata"),
		}, "frp_client_id", "frp_client_proxy_id", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.UpdateFRPClientProxyRequest](args)
			if err != nil {
				return nil, err
			}
			return frpproxy.UpdateFRPClientProxy(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "delete_frp_proxy",
		Description: "Delete an FRP tunnel proxy.",
		Scope:       "frp_proxy:write",
		Annotations: writeAnnotations("Delete FRP Proxy", true),
		InputSchema: objSchema(map[string]any{
			"frp_client_id":       strProp("FRP client ID"),
			"frp_client_proxy_id": strProp("FRP client proxy ID"),
			"expected_version":    intProp("Current client version"),
		}, "frp_client_id", "frp_client_proxy_id", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.DeleteFRPClientProxyRequest](args)
			if err != nil {
				return nil, err
			}
			return frpproxy.DeleteFRPClientProxy(ctx, req)
		},
	})
}

func registerFRPVisitorTools(r *Registry) {
	r.Register(Tool{
		Name:        "list_frp_visitors",
		Description: "List STCP/XTCP/SUDP visitors for an FRP client.",
		Scope:       "frp_visitor:read",
		Annotations: readOnlyAnnotations("List FRP Visitors"),
		InputSchema: objSchema(map[string]any{
			"frp_client_id": strProp("FRP client ID"),
		}, "frp_client_id"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.ListFRPClientVisitorsRequest](args)
			if err != nil {
				return nil, err
			}
			return frpvisitor.ListFRPClientVisitors(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "get_frp_visitor",
		Description: "Get a single FRP visitor detail.",
		Scope:       "frp_visitor:read",
		Annotations: readOnlyAnnotations("Get FRP Visitor"),
		InputSchema: objSchema(map[string]any{
			"frp_client_id":         strProp("FRP client ID"),
			"frp_client_visitor_id": strProp("FRP client visitor ID"),
		}, "frp_client_id", "frp_client_visitor_id"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.GetFRPClientVisitorRequest](args)
			if err != nil {
				return nil, err
			}
			return frpvisitor.GetFRPClientVisitor(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "create_frp_visitor",
		Description: "Create an FRP visitor under an FRP client.",
		Scope:       "frp_visitor:write",
		Annotations: writeAnnotations("Create FRP Visitor", false),
		InputSchema: objSchema(map[string]any{
			"frp_client_id":     strProp("FRP client ID"),
			"expected_version":  intProp("Current client version"),
			"typed_config_json": strProp("Base64-encoded typed visitor config JSON"),
		}, "frp_client_id", "expected_version", "typed_config_json"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.CreateFRPClientVisitorRequest](args)
			if err != nil {
				return nil, err
			}
			return frpvisitor.CreateFRPClientVisitor(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "update_frp_visitor",
		Description: "Update an FRP visitor configuration.",
		Scope:       "frp_visitor:write",
		Annotations: writeAnnotations("Update FRP Visitor", false),
		InputSchema: objSchema(map[string]any{
			"frp_client_id":         strProp("FRP client ID"),
			"frp_client_visitor_id": strProp("FRP client visitor ID"),
			"expected_version":      intProp("Current client version"),
			"typed_config_json":     strProp("Base64-encoded typed visitor config JSON"),
		}, "frp_client_id", "frp_client_visitor_id", "expected_version", "typed_config_json"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.UpdateFRPClientVisitorRequest](args)
			if err != nil {
				return nil, err
			}
			return frpvisitor.UpdateFRPClientVisitor(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "delete_frp_visitor",
		Description: "Delete an FRP visitor.",
		Scope:       "frp_visitor:write",
		Annotations: writeAnnotations("Delete FRP Visitor", true),
		InputSchema: objSchema(map[string]any{
			"frp_client_id":         strProp("FRP client ID"),
			"frp_client_visitor_id": strProp("FRP client visitor ID"),
			"expected_version":      intProp("Current client version"),
		}, "frp_client_id", "frp_client_visitor_id", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.DeleteFRPClientVisitorRequest](args)
			if err != nil {
				return nil, err
			}
			return frpvisitor.DeleteFRPClientVisitor(ctx, req)
		},
	})
}
