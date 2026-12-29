package agentcmd

import (
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"go.uber.org/fx"
)

var (
	AgentMod = fx.Module("cmd.agent", fx.Provide(
		NewWireGuardManager,
		NewWorkerExecManager,
		NewWorkersManager,
		fx.Annotate(NewWatcher, fx.ResultTags(`name:"agentTaskManager"`)),
	))

	ApplicationMod = fx.Module("application", fx.Provide(
		logger.Logger,
		logger.Instance,
		NewLogHookManager,
		NewBaseApp,
		NewContext,
		NewAndFinishNormalContext,
	))
)

// Ensure conf import is retained if needed by package doc/build checks.
var _ = conf.Config{}
