//go:build !agent_lite

package agentcmd

import (
	"context"
	"fmt"
	"os"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/workerd"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"go.uber.org/fx"
)

func NewWorkersManager(lx fx.Lifecycle, mgr app.WorkerExecManager, appInstance app.Application) app.WorkersManager {
	workerMgr := workerd.NewWorkersManager()
	appInstance.SetWorkersManager(workerMgr)

	lx.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			workerMgr.StopAllWorkers(app.NewContext(ctx, appInstance))
			logger.Logger(ctx).Info("stop all workers")
			return nil
		},
	})

	return workerMgr
}

func NewWorkerExecManager(cfg conf.Config, appInstance app.Application) (app.WorkerExecManager, error) {
	workerdBinaryPath := cfg.Agent.Worker.WorkerdBinaryPath
	workerdWorkDir := cfg.Agent.Worker.WorkerdWorkDir

	if err := os.MkdirAll(workerdWorkDir, os.ModePerm); err != nil {
		return nil, fmt.Errorf("create worker directory: %w", err)
	}

	mgr := workerd.NewExecManager(workerdBinaryPath, nil)
	appInstance.SetWorkerExecManager(mgr)
	return mgr, nil
}
