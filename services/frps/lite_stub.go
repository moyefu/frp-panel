//go:build agent_lite

package frps

import (
	"context"
	"errors"

	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	v1 "github.com/fatedier/frp/pkg/config/v1"
)

var errFRPSDisabledInLite = errors.New("frp server (gateway) is not included in agent-lite build; switch node to standard agent binary")

func ValidateFRPServerConfig(*v1.ServerConfig) error {
	return errFRPSDisabledInLite
}

func NewFRPServerService(*v1.ServerConfig, *pb.FRPServerAuth) (app.FRPServerService, error) {
	return nil, errFRPSDisabledInLite
}

func NewFRPServerManager() app.FRPServerManager {
	return &liteFRPServerManager{}
}

type liteFRPServerManager struct{}

func (m *liteFRPServerManager) TryGetRuntime(string) (*pb.FRPServerRuntimeInfo, bool) {
	return nil, false
}

func (m *liteFRPServerManager) WithServerLock(string, func(app.FRPServerInstance) error) error {
	return errFRPSDisabledInLite
}

func (m *liteFRPServerManager) GetRuntimeInfo(string) (*pb.FRPServerRuntimeInfo, bool) {
	return nil, false
}

func (m *liteFRPServerManager) Add(string, app.FRPServerService) {}

func (m *liteFRPServerManager) Get(string) app.FRPServerService {
	return nil
}

func (m *liteFRPServerManager) Delete(string) {}

func (m *liteFRPServerManager) Set(string, app.FRPServerService) {}

func (m *liteFRPServerManager) Run(context.Context, string) {}

func (m *liteFRPServerManager) Stop(string) {}

func (m *liteFRPServerManager) StopAll() {}

func (m *liteFRPServerManager) DeleteAll() {}

func (m *liteFRPServerManager) RunAll(context.Context) {}

func (m *liteFRPServerManager) List() []string {
	return nil
}
