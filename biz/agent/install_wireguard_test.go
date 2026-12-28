package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestResolveWindowsWireGuardMSIURL(t *testing.T) {
	url, err := resolveWindowsWireGuardMSIURL("amd64", "")
	require.NoError(t, err)
	require.Equal(t, "https://download.wireguard.com/windows-client/wireguard-amd64-0.5.3.msi", url)

	url, err = resolveWindowsWireGuardMSIURL("arm64", "")
	require.NoError(t, err)
	require.Equal(t, "https://download.wireguard.com/windows-client/wireguard-arm64-0.5.3.msi", url)

	url, err = resolveWindowsWireGuardMSIURL("386", "")
	require.NoError(t, err)
	require.Equal(t, "https://download.wireguard.com/windows-client/wireguard-x86-0.5.3.msi", url)

	_, err = resolveWindowsWireGuardMSIURL("riscv64", "")
	require.Error(t, err)

	url, err = resolveWindowsWireGuardMSIURL("amd64", "https://mirror.example.com/wireguard.msi")
	require.NoError(t, err)
	require.Equal(t, "https://mirror.example.com/wireguard.msi", url)

	_, err = resolveWindowsWireGuardMSIURL("amd64", "ftp://example.com/wg.msi")
	require.Error(t, err)
}

func TestHandleAgentDataActionInstallWireGuard(t *testing.T) {
	orig := runInstallWireGuard
	t.Cleanup(func() { runInstallWireGuard = orig })

	var gotURL, gotProxy string
	runInstallWireGuard = func(_ context.Context, downloadURL, httpProxy string) (string, bool, error) {
		gotURL = downloadURL
		gotProxy = httpProxy
		return `C:\Program Files\WireGuard\wireguard.exe`, true, nil
	}

	reqJSON, err := json.Marshal(defs.AgentDataActionRequest{
		Action:      defs.AgentActionInstallWireGuard,
		DownloadURL: "https://mirror.example.com/wg.msi",
		HTTPProxy:   "http://127.0.0.1:7890",
	})
	require.NoError(t, err)
	envBytes, err := proto.Marshal(wrapperspb.Bytes(reqJSON))
	require.NoError(t, err)

	msg := HandleMasterMessage(app.NewContext(context.Background(), nil), &pb.MasterMessage{
		Event:     pb.Event_EVENT_DATA,
		AgentId:   "a1",
		RequestId: "r1",
		SessionId: "s1",
		Kind:      pb.MessageKind_MESSAGE_KIND_REQUEST,
		Data:      envBytes,
	})
	require.Equal(t, pb.MessageKind_MESSAGE_KIND_RESPONSE, msg.GetKind())
	require.Equal(t, pb.Event_EVENT_DATA, msg.GetEvent())
	require.Equal(t, "https://mirror.example.com/wg.msi", gotURL)
	require.Equal(t, "http://127.0.0.1:7890", gotProxy)

	var outWrapper wrapperspb.BytesValue
	require.NoError(t, proto.Unmarshal(msg.GetData(), &outWrapper))
	var resp defs.AgentDataActionResponse
	require.NoError(t, json.Unmarshal(outWrapper.GetValue(), &resp))
	require.Equal(t, 200, resp.Code)
	require.True(t, resp.AlreadyInstalled)
	require.Equal(t, `C:\Program Files\WireGuard\wireguard.exe`, resp.ExecutablePath)
	require.NotEmpty(t, resp.RuntimeEnv)
}
