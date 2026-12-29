package mcp

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

var (
	protoMarshalOpts   = protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: false}
	protoUnmarshalOpts = protojson.UnmarshalOptions{DiscardUnknown: true}
)

// ToolAnnotations communicates safety hints to MCP clients.
type ToolAnnotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    bool   `json:"readOnlyHint"`
	DestructiveHint bool   `json:"destructiveHint,omitempty"`
	IdempotentHint  bool   `json:"idempotentHint,omitempty"`
	OpenWorldHint   bool   `json:"openWorldHint,omitempty"`
}

// ToolHandler executes one MCP tool and returns a structured JSON-serializable result.
type ToolHandler func(ctx *app.Context, user models.UserInfo, token models.APIToken, args json.RawMessage) (any, error)

// Tool defines an MCP tool entry with its required scope and JSON Schema.
type Tool struct {
	Name        string
	Description string
	Scope       string
	AdminOnly   bool
	Annotations ToolAnnotations
	InputSchema map[string]any
	Handler     ToolHandler
}

type toolDescriptor struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema map[string]any  `json:"inputSchema"`
	Annotations ToolAnnotations `json:"annotations"`
}

type Registry struct {
	order []string
	tools map[string]Tool
}

func newRegistry() *Registry {
	return &Registry{
		tools: make(map[string]Tool),
	}
}

func (r *Registry) Register(t Tool) {
	if _, exists := r.tools[t.Name]; !exists {
		r.order = append(r.order, t.Name)
	}
	r.tools[t.Name] = t
}

func canUseTool(token models.APIToken, user models.UserInfo, t Tool) bool {
	if t.AdminOnly && (user == nil || !user.IsAdmin()) {
		return false
	}
	return defs.HasScope(token.Scopes, t.Scope)
}

func (r *Registry) ListVisible(token models.APIToken, user models.UserInfo) []toolDescriptor {
	out := make([]toolDescriptor, 0, len(r.order))
	for _, name := range r.order {
		t := r.tools[name]
		if !canUseTool(token, user, t) {
			continue
		}
		schema := t.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		out = append(out, toolDescriptor{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schema,
			Annotations: t.Annotations,
		})
	}
	return out
}

func (r *Registry) Call(ctx *app.Context, token models.APIToken, user models.UserInfo, name string, args json.RawMessage) (map[string]any, *jsonRPCError) {
	t, exists := r.tools[name]
	if !exists {
		return nil, &jsonRPCError{Code: rpcErrMethodNotFound, Message: fmt.Sprintf("unknown tool: %s", name)}
	}
	if !canUseTool(token, user, t) {
		msg := fmt.Sprintf("permission denied: tool %q requires scope %q", name, t.Scope)
		if t.AdminOnly && (user == nil || !user.IsAdmin()) {
			msg = fmt.Sprintf("permission denied: tool %q requires admin role", name)
		}
		return errorToolResult(msg), nil
	}
	result, err := t.Handler(ctx, user, token, args)
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return okToolResult(result), nil
}

func errorToolResult(msg string) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": msg},
		},
		"isError": true,
	}
}

func okToolResult(value any) map[string]any {
	raw, err := marshalResultJSON(value)
	if err != nil {
		return errorToolResult("failed to serialize result: " + err.Error())
	}
	var structured any
	if err := json.Unmarshal(raw, &structured); err != nil {
		return map[string]any{
			"content": []map[string]any{
				{"type": "text", "text": string(raw)},
			},
			"isError": false,
		}
	}
	res := map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": string(raw)},
		},
		"isError": false,
	}
	if _, isMap := structured.(map[string]any); isMap {
		res["structuredContent"] = structured
	}
	return res
}

func marshalResultJSON(value any) ([]byte, error) {
	if value == nil {
		return []byte("{}"), nil
	}
	if msg, ok := value.(proto.Message); ok {
		return protoMarshalOpts.Marshal(msg)
	}
	return json.Marshal(value)
}

func unmarshalProtoArgs[Req any, P interface {
	*Req
	proto.Message
}](raw json.RawMessage) (*Req, error) {
	req := new(Req)
	if len(raw) == 0 || string(raw) == "null" {
		return req, nil
	}
	if err := protoUnmarshalOpts.Unmarshal(raw, P(req)); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	return req, nil
}

func objSchema(props map[string]any, required ...string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	s := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func strProp(desc string) map[string]any  { return map[string]any{"type": "string", "description": desc} }
func intProp(desc string) map[string]any  { return map[string]any{"type": "integer", "description": desc} }
func boolProp(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }
func arrStrProp(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}
func objProp(desc string) map[string]any { return map[string]any{"type": "object", "description": desc} }
func enumProp(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "enum": values, "description": desc}
}

func readOnlyAnnotations(title string) ToolAnnotations {
	return ToolAnnotations{Title: title, ReadOnlyHint: true, IdempotentHint: true}
}

func writeAnnotations(title string, destructive bool) ToolAnnotations {
	return ToolAnnotations{Title: title, ReadOnlyHint: false, DestructiveHint: destructive}
}

// flexInt64 accepts either a JSON number (1) or a protojson string ("1").
type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		unquoted, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		if strings.TrimSpace(unquoted) == "" {
			*f = 0
			return nil
		}
		v, err := strconv.ParseInt(strings.TrimSpace(unquoted), 10, 64)
		if err != nil {
			return err
		}
		*f = flexInt64(v)
		return nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return err
	}
	*f = flexInt64(v)
	return nil
}

// protoResult converts a protobuf message to a plain JSON map for composing composite tool outputs.
func protoToMap(msg proto.Message) any {
	if msg == nil {
		return nil
	}
	raw, err := protoMarshalOpts.Marshal(msg)
	if err != nil {
		return nil
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}
