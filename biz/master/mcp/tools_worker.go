package mcp

import (
	"encoding/json"
	"fmt"

	frpproxy "github.com/VaalaCat/frp-panel/biz/master/frp/client/proxy"
	"github.com/VaalaCat/frp-panel/biz/master/worker"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
)

func registerWorkerTools(r *Registry) {
	r.Register(Tool{
		Name:        "list_workers",
		Description: "List workerd Workers with pagination and keyword filtering.",
		Scope:       "worker:read",
		Annotations: readOnlyAnnotations("List Workers"),
		InputSchema: objSchema(map[string]any{
			"page":      intProp("Page number"),
			"page_size": intProp("Page size"),
			"keyword":   strProp("Optional keyword filter"),
		}),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.ListWorkersRequest](args)
			if err != nil {
				return nil, err
			}
			return worker.ListWorkersV2(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "get_worker",
		Description: "Get Worker details, optionally including runtime status on a specific agent and/or ingress tunnels.",
		Scope:       "worker:read",
		Annotations: readOnlyAnnotations("Get Worker"),
		InputSchema: objSchema(map[string]any{
			"worker_id":         strProp("Worker ID"),
			"agent_id":          strProp("Agent ID (required if include_runtime=true)"),
			"include_runtime":   boolProp("Include live worker runtime on agent_id"),
			"include_ingresses": boolProp("Include worker ingress proxy tunnels"),
		}, "worker_id"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				WorkerID         string `json:"worker_id"`
				AgentID          string `json:"agent_id"`
				IncludeRuntime   bool   `json:"include_runtime"`
				IncludeIngresses bool   `json:"include_ingresses"`
			}](args)
			if err != nil {
				return nil, err
			}
			info, err := worker.GetWorkerV2(ctx, &pb.GetWorkerRequest{WorkerId: &in.WorkerID})
			if err != nil {
				return nil, err
			}
			if !in.IncludeRuntime && !in.IncludeIngresses {
				return info, nil
			}
			out := map[string]any{"worker": protoToMap(info)}
			if in.IncludeRuntime && in.AgentID != "" {
				if rt, err := worker.GetWorkerRuntime(ctx, &pb.GetWorkerRuntimeRequest{WorkerId: in.WorkerID, AgentId: in.AgentID}); err == nil {
					out["runtime"] = protoToMap(rt)
				} else {
					out["runtime_error"] = err.Error()
				}
			}
			if in.IncludeIngresses {
				if ing, err := frpproxy.ListWorkerIngresses(ctx, &pb.ListWorkerIngressesRequest{WorkerId: in.WorkerID}); err == nil {
					out["ingresses"] = protoToMap(ing)
				} else {
					out["ingresses_error"] = err.Error()
				}
			}
			return out, nil
		},
	})

	r.Register(Tool{
		Name:        "create_worker",
		Description: "Create a workerd Worker using CreateWorkerRequest proto-JSON fields.",
		Scope:       "worker:write",
		Annotations: writeAnnotations("Create Worker", false),
		InputSchema: objSchema(map[string]any{
			"worker":    objProp("common.Worker object (name, code, config_template, etc.)"),
			"agent_ids": arrStrProp("Target agent IDs to deploy this worker"),
		}, "worker"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.CreateWorkerRequest](args)
			if err != nil {
				return nil, err
			}
			return worker.CreateWorkerV2(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "update_worker",
		Description: "Update a workerd Worker using UpdateWorkerRequest proto-JSON fields.",
		Scope:       "worker:write",
		Annotations: writeAnnotations("Update Worker", false),
		InputSchema: objSchema(map[string]any{
			"worker":           objProp("common.Worker object with worker_id and updated fields"),
			"expected_version": intProp("Current worker version"),
			"agent_ids":        arrStrProp("Updated target agent IDs"),
		}, "worker", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.UpdateWorkerRequest](args)
			if err != nil {
				return nil, err
			}
			return worker.UpdateWorkerV2(ctx, req)
		},
	})

	r.Register(Tool{
		Name:        "manage_worker_deployment",
		Description: "Redeploy a Worker to agents or create an ingress tunnel for a Worker.",
		Scope:       "worker:write",
		Annotations: writeAnnotations("Manage Worker Deployment", false),
		InputSchema: objSchema(map[string]any{
			"action":            enumProp("Operation", "redeploy", "create_ingress"),
			"worker_id":         strProp("Worker ID"),
			"expected_version":  intProp("Current version"),
			"agent_ids":         arrStrProp("Agent IDs (for redeploy)"),
			"frp_client_id":     strProp("FRP client ID (for create_ingress)"),
			"typed_config_json": strProp("Base64-encoded typed proxy config JSON (for create_ingress)"),
		}, "action", "worker_id", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Action string `json:"action"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch in.Action {
			case "redeploy":
				req, err := unmarshalProtoArgs[pb.RedeployWorkerRequest](args)
				if err != nil {
					return nil, err
				}
				return worker.RedeployWorkerV2(ctx, req)
			case "create_ingress":
				req, err := unmarshalProtoArgs[pb.CreateWorkerIngressV2Request](args)
				if err != nil {
					return nil, err
				}
				return frpproxy.CreateWorkerIngress(ctx, req)
			default:
				return nil, fmt.Errorf("unsupported action %q", in.Action)
			}
		},
	})

	r.Register(Tool{
		Name:        "delete_worker",
		Description: "Delete a workerd Worker permanently.",
		Scope:       "worker:write",
		Annotations: writeAnnotations("Delete Worker", true),
		InputSchema: objSchema(map[string]any{
			"worker_id":        strProp("Worker ID"),
			"expected_version": intProp("Current worker version"),
		}, "worker_id", "expected_version"),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			req, err := unmarshalProtoArgs[pb.RemoveWorkerRequest](args)
			if err != nil {
				return nil, err
			}
			return worker.DeleteWorkerV2(ctx, req)
		},
	})
}
