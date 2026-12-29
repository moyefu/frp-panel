package mcp

import (
	"encoding/json"
	"fmt"

	wgHandler "github.com/VaalaCat/frp-panel/biz/master/wg"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
)

func registerWGTools(r *Registry) {
	r.Register(Tool{
		Name:        "list_wg_resources",
		Description: "List WireGuard resources by kind: networks, interfaces, endpoints, or links.",
		Scope:       "wireguard:read",
		Annotations: readOnlyAnnotations("List WireGuard Resources"),
		InputSchema: objSchema(map[string]any{
			"resource":       enumProp("Resource type", "networks", "interfaces", "endpoints", "links"),
			"page":           intProp("Page number"),
			"page_size":      intProp("Page size"),
			"keyword":        strProp("Optional keyword filter"),
			"network_uuid":   strProp("Optional network UUID filter"),
			"agent_id":       strProp("Optional agent ID filter"),
			"wireguard_uuid": strProp("Optional interface UUID filter (for endpoints)"),
		}, "resource"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Resource string `json:"resource"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Resource {
			case "networks":
				req, err := unmarshalProtoArgs[pb.ListNetworksRequest](args)
				if err != nil {
					return nil, err
				}
				if req.Page == nil || req.GetPage() < 1 {
					p := int32(1)
					req.Page = &p
				}
				if req.PageSize == nil || req.GetPageSize() < 1 {
					ps := int32(50)
					req.PageSize = &ps
				}
				return wgHandler.WithResourceUUIDs(wgHandler.ListNetworks)(ctx, req)
			case "interfaces":
				req, err := unmarshalProtoArgs[pb.ListWireGuardsRequest](args)
				if err != nil {
					return nil, err
				}
				if req.Page == nil || req.GetPage() < 1 {
					p := int32(1)
					req.Page = &p
				}
				if req.PageSize == nil || req.GetPageSize() < 1 {
					ps := int32(50)
					req.PageSize = &ps
				}
				return wgHandler.WithResourceUUIDs(wgHandler.ListWireGuards)(ctx, req)
			case "endpoints":
				req, err := unmarshalProtoArgs[pb.ListEndpointsRequest](args)
				if err != nil {
					return nil, err
				}
				if req.Page == nil || req.GetPage() < 1 {
					p := int32(1)
					req.Page = &p
				}
				if req.PageSize == nil || req.GetPageSize() < 1 {
					ps := int32(50)
					req.PageSize = &ps
				}
				return wgHandler.WithResourceUUIDs(wgHandler.ListEndpoints)(ctx, req)
			case "links":
				req, err := unmarshalProtoArgs[pb.ListWireGuardLinksRequest](args)
				if err != nil {
					return nil, err
				}
				if req.Page == nil || req.GetPage() < 1 {
					p := int32(1)
					req.Page = &p
				}
				if req.PageSize == nil || req.GetPageSize() < 1 {
					ps := int32(50)
					req.PageSize = &ps
				}
				return wgHandler.WithResourceUUIDs(wgHandler.ListWireGuardLinks)(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported resource %q", in.Resource)
			}
		},
	})

	r.Register(Tool{
		Name:        "get_wg_resource",
		Description: "Get a WireGuard resource or helper value: network, interface, interface_runtime, endpoint, link, next_address, or external_device_conf.",
		Scope:       "wireguard:read",
		Annotations: readOnlyAnnotations("Get WireGuard Resource"),
		InputSchema: objSchema(map[string]any{
			"resource":       enumProp("Resource/query kind", "network", "interface", "interface_runtime", "endpoint", "link", "next_address", "external_device_conf"),
			"uuid":           strProp("Resource UUID (for network/interface/interface_runtime/endpoint/link)"),
			"network_uuid":   strProp("Network UUID (for next_address)"),
			"wireguard_uuid": strProp("WireGuard interface UUID (for external_device_conf)"),
		}, "resource"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Resource string `json:"resource"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Resource {
			case "network":
				req, err := unmarshalProtoArgs[pb.GetNetworkRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.GetNetwork)(ctx, req)
			case "interface":
				req, err := unmarshalProtoArgs[pb.GetWireGuardRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.GetWireGuard)(ctx, req)
			case "interface_runtime":
				req, err := unmarshalProtoArgs[pb.GetWireGuardRuntimeInfoRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.GetWireGuardRuntimeInfo)(ctx, req)
			case "endpoint":
				req, err := unmarshalProtoArgs[pb.GetEndpointRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.GetEndpoint)(ctx, req)
			case "link":
				req, err := unmarshalProtoArgs[pb.GetWireGuardLinkRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.GetWireGuardLink)(ctx, req)
			case "next_address":
				req, err := unmarshalProtoArgs[pb.GetNextAddressRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.GetNextAddress)(ctx, req)
			case "external_device_conf":
				req, err := unmarshalProtoArgs[pb.GetExternalDeviceConfRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.GetExternalDeviceConf)(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported resource %q", in.Resource)
			}
		},
	})

	r.Register(Tool{
		Name:        "inspect_wg_network",
		Description: "Inspect WireGuard network topology, recent route change events, or run hop-by-hop link diagnostics.",
		Scope:       "wireguard:read",
		Annotations: readOnlyAnnotations("Inspect WireGuard Network"),
		InputSchema: objSchema(map[string]any{
			"action":             enumProp("Inspection action", "topology", "route_events", "diagnose"),
			"uuid":               strProp("Network UUID (for topology)"),
			"spf":                boolProp("Use SPF routing (for topology)"),
			"network_uuid":       strProp("Network UUID (for route_events/diagnose)"),
			"limit":              intProp("Max route events (for route_events)"),
			"src_wireguard_uuid": strProp("Source interface UUID (for diagnose)"),
			"dst_wireguard_uuid": strProp("Destination interface UUID (for diagnose)"),
			"kinds":              arrStrProp("Diagnostic checks: ping, path, port"),
			"port":               intProp("Target port when kinds includes port"),
		}, "action"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "topology":
				req, err := unmarshalProtoArgs[pb.GetNetworkTopologyRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.GetNetworkTopology)(ctx, req)
			case "route_events":
				req, err := unmarshalProtoArgs[pb.ListRouteEventsRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.ListRouteEvents)(ctx, req)
			case "diagnose":
				req, err := unmarshalProtoArgs[pb.DiagnoseNetworkRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.DiagnoseNetwork)(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "manage_wg_network",
		Description: "Create, update, or delete a WireGuard network.",
		Scope:       "wireguard:write",
		Annotations: writeAnnotations("Manage WireGuard Network", true),
		InputSchema: objSchema(map[string]any{
			"action":  enumProp("Operation", "create", "update", "delete"),
			"network": objProp("wireguard.Network object (for create/update)"),
			"uuid":    strProp("Network UUID (for delete)"),
		}, "action"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "create":
				req, err := unmarshalProtoArgs[pb.CreateNetworkRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.CreateNetwork)(ctx, req)
			case "update":
				req, err := unmarshalProtoArgs[pb.UpdateNetworkRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.UpdateNetwork)(ctx, req)
			case "delete":
				req, err := unmarshalProtoArgs[pb.DeleteNetworkRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.DeleteNetwork)(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "manage_wg_interface",
		Description: "Create, update, delete, restart, or rotate keys for a WireGuard interface.",
		Scope:       "wireguard:write",
		Annotations: writeAnnotations("Manage WireGuard Interface", true),
		InputSchema: objSchema(map[string]any{
			"action":           enumProp("Operation", "create", "update", "delete", "restart", "rotate_key"),
			"wireguard_config": objProp("wireguard.WireGuardConfig object (for create/update)"),
			"update_type":      strProp("Optional update enum (for update)"),
			"uuid":             strProp("Interface UUID (for delete/restart)"),
			"wireguard_uuid":   strProp("Interface UUID (for rotate_key)"),
		}, "action"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "create":
				req, err := unmarshalProtoArgs[pb.CreateWireGuardRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.CreateWireGuard)(ctx, req)
			case "update":
				req, err := unmarshalProtoArgs[pb.UpdateWireGuardRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.UpdateWireGuard)(ctx, req)
			case "delete":
				req, err := unmarshalProtoArgs[pb.DeleteWireGuardRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.DeleteWireGuard)(ctx, req)
			case "restart":
				req, err := unmarshalProtoArgs[pb.RestartWireGuardRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.RestartWireGuard)(ctx, req)
			case "rotate_key":
				req, err := unmarshalProtoArgs[pb.RotateWireGuardKeyRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.RotateWireGuardKey)(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "manage_wg_endpoint",
		Description: "Create, update, or delete a WireGuard endpoint.",
		Scope:       "wireguard:write",
		Annotations: writeAnnotations("Manage WireGuard Endpoint", true),
		InputSchema: objSchema(map[string]any{
			"action":   enumProp("Operation", "create", "update", "delete"),
			"endpoint": objProp("wireguard.Endpoint object (for create/update)"),
			"uuid":     strProp("Endpoint UUID (for delete)"),
		}, "action"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "create":
				req, err := unmarshalProtoArgs[pb.CreateEndpointRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.CreateEndpoint)(ctx, req)
			case "update":
				req, err := unmarshalProtoArgs[pb.UpdateEndpointRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.UpdateEndpoint)(ctx, req)
			case "delete":
				req, err := unmarshalProtoArgs[pb.DeleteEndpointRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.DeleteEndpoint)(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "manage_wg_link",
		Description: "Create, update, or delete a WireGuard link.",
		Scope:       "wireguard:write",
		Annotations: writeAnnotations("Manage WireGuard Link", true),
		InputSchema: objSchema(map[string]any{
			"action":         enumProp("Operation", "create", "update", "delete"),
			"wireguard_link": objProp("wireguard.WireGuardLink object (for create/update)"),
			"uuid":           strProp("Link UUID (for delete)"),
		}, "action"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "create":
				req, err := unmarshalProtoArgs[pb.CreateWireGuardLinkRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.CreateWireGuardLink)(ctx, req)
			case "update":
				req, err := unmarshalProtoArgs[pb.UpdateWireGuardLinkRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.UpdateWireGuardLink)(ctx, req)
			case "delete":
				req, err := unmarshalProtoArgs[pb.DeleteWireGuardLinkRequest](args)
				if err != nil {
					return nil, err
				}
				return wgHandler.WithResourceUUIDs(wgHandler.DeleteWireGuardLink)(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})
}
