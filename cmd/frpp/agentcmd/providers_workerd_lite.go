//go:build agent_lite

package agentcmd

import (
	"errors"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"go.uber.org/fx"
)

var errWorkerdDisabledInLite = errors.New("workerd functions are not included in agent-lite build; switch node to standard agent binary")

type liteWorkersManager struct{}

func (m *liteWorkersManager) ApplyWorker(*app.Context, *pb.Worker) error {
	return errWorkerdDisabledInLite
}

func (m *liteWorkersManager) RedeployWorker(*app.Context, *pb.Worker) error {
	return errWorkerdDisabledInLite
}

func (m *liteWorkersManager) RecordWorkerApplyError(*app.Context, string, int64, error) {}

func (m *liteWorkersManager) DeleteWorker(*app.Context, string) error {
	return nil
}

func (m *liteWorkersManager) StopAllWorkers(*app.Context) {}

func (m *liteWorkersManager) DeleteAllWorkers(*app.Context) {}

func (m *liteWorkersManager) ListWorkers() []string {
	return nil
}

func (m *liteWorkersManager) GetWorkerRuntime(*app.Context, string) (*pb.WorkerRuntimeInfo, bool) {
	return nil, false
}

func (m *liteWorkersManager) GetWorker(*app.Context, string) (app.WorkerController, bool) {
	return nil, false
}

func (m *liteWorkersManager) RunWorker(*app.Context, string, app.WorkerController) error {
	return errWorkerdDisabledInLite
}

func (m *liteWorkersManager) StopWorker(*app.Context, string) error {
	return nil
}

func (m *liteWorkersManager) GetWorkerStatus(*app.Context, string) (defs.WorkerStatus, error) {
	return defs.WorkerStatus_Inactive, errWorkerdDisabledInLite
}

func (m *liteWorkersManager) InstallWorkerd(*app.Context, string, string) (string, error) {
	return "", errWorkerdDisabledInLite
}

type liteWorkerExecManager struct{}

func (m *liteWorkerExecManager) RunCmd(string, string, []string) {}

func (m *liteWorkerExecManager) ExitCmd(string) {}

func (m *liteWorkerExecManager) ExitAllCmd() {}

func (m *liteWorkerExecManager) UpdateBinaryPath(string) {}

func NewWorkersManager(_ fx.Lifecycle, _ app.WorkerExecManager, appInstance app.Application) app.WorkersManager {
	mgr := &liteWorkersManager{}
	appInstance.SetWorkersManager(mgr)
	return mgr
}

func NewWorkerExecManager(_ conf.Config, appInstance app.Application) (app.WorkerExecManager, error) {
	mgr := &liteWorkerExecManager{}
	appInstance.SetWorkerExecManager(mgr)
	return mgr, nil
}
