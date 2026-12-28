package defs

import "encoding/json"

const (
	// AgentActionInstallWireGuard 用于通过 EVENT_DATA 通知 Windows 节点安装官方 WireGuard。
	AgentActionInstallWireGuard = "install_wireguard"
)

// AgentDataActionRequest 是通过 pb.Event_EVENT_DATA 传递的通用 JSON 请求载荷。
type AgentDataActionRequest struct {
	Action      string `json:"action"`
	DownloadURL string `json:"download_url,omitempty"`
	HTTPProxy   string `json:"http_proxy,omitempty"`
}

// AgentDataActionResponse 是通过 pb.Event_EVENT_DATA 返回的通用 JSON 响应载荷。
type AgentDataActionResponse struct {
	Code             int             `json:"code"`
	Message          string          `json:"message"`
	AlreadyInstalled bool            `json:"already_installed,omitempty"`
	ExecutablePath   string          `json:"executable_path,omitempty"`
	RuntimeEnv       json.RawMessage `json:"runtime_env,omitempty"`
}
