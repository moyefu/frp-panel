package agentcmd

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	bizcommon "github.com/VaalaCat/frp-panel/biz/common"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/watcher"
	"github.com/VaalaCat/frp-panel/services/wg"
	"github.com/VaalaCat/frp-panel/services/workerd"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"go.uber.org/fx"
)

type Finish struct {
	fx.Out

	Context context.Context
}

// NewLogHookManager 配置节点历史日志，目录不可用时保留实时日志。
func NewLogHookManager(param struct {
	fx.In
	Cfg conf.Config `name:"originConfig"`
}) (app.StreamLogHookMgr, error) {
	// 1. 为节点选择平台目录，并按身份隔离日志。
	cfg := param.Cfg
	if cfg.Agent.ID == "" {
		return bizcommon.NewHookMgr(logger.Instance()), nil
	}
	dir := cfg.Logger.HistoryDir
	if dir == "" {
		dir = defaultAgentLogDirectory()
	}
	identity := sha256.Sum256([]byte(cfg.Agent.APIURL + "\x00" + cfg.Agent.ID))
	dir = filepath.Join(dir, fmt.Sprintf("%x", identity[:16]))

	// 2. 目录由 OpenHistory 在节点注册后创建。
	log := logger.Instance()
	capacity := cfg.Logger.HistoryMaxMB
	if capacity == 0 {
		capacity = 64
	}
	if capacity < 1 || capacity > 1048576 {
		log.Warn("LOGGER_HISTORY_MAX_MB must be between 1 and 1048576; using live logs only")
		return bizcommon.NewHookMgr(log), nil
	}
	return bizcommon.NewHookMgrWithHistory(log, dir, capacity<<20), nil
}

func defaultAgentLogDirectory() string {
	switch runtime.GOOS {
	case "linux":
		if os.Geteuid() == 0 {
			return "/var/log/frpp-v02"
		}
		if state := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(state) {
			return filepath.Join(state, "frpp-v02", "logs")
		}
		if home := os.Getenv("HOME"); home != "" {
			return filepath.Join(home, ".local", "state", "frpp-v02", "logs")
		}
	case "darwin":
		if os.Geteuid() == 0 {
			return "/Library/Logs/frpp-v02"
		}
		if home := os.Getenv("HOME"); home != "" {
			return filepath.Join(home, "Library", "Logs", "frpp-v02")
		}
	case "windows":
		if data := os.Getenv("ProgramData"); data != "" {
			return filepath.Join(data, "frpp-v02", "logs")
		}
	}
	return filepath.Join(os.TempDir(), "frpp-v02", "logs")
}

func NewBaseApp(param struct {
	fx.In

	Cfg         conf.Config            `name:"originConfig"`
	Connections app.ControlConnections `optional:"true"`
	GeoIP       app.GeoIPResolver      `optional:"true"`
	HookMgr     app.StreamLogHookMgr
	PtyMgr      app.ShellPTYMgr `optional:"true"`
	TunnelMgr   app.TunnelMgr   `optional:"true"`
}) app.Application {
	appInstance := app.NewApp()
	appInstance.SetConfig(param.Cfg)
	appInstance.SetControlConnections(param.Connections)
	appInstance.SetGeoIPResolver(param.GeoIP)
	appInstance.SetStreamLogHookMgr(param.HookMgr)
	appInstance.SetShellPTYMgr(param.PtyMgr)
	appInstance.SetTunnelMgr(param.TunnelMgr)
	appInstance.SetAgentRecvMap(&sync.Map{})
	appInstance.SetNetworkTopologyCache(wg.NewNetworkTopologyCache())
	appInstance.SetRouteStateCache(wg.NewRouteStateCache())
	return appInstance
}

func NewContext(appInstance app.Application) *app.Context {
	return app.NewContext(context.Background(), appInstance)
}

func NewAndFinishNormalContext(param struct {
	fx.In

	Ctx *app.Context
	Cfg conf.Config
}) Finish {
	return Finish{
		Context: param.Ctx,
	}
}

func NewWatcher() watcher.Client {
	return watcher.NewClient()
}

const splitter = "\n--------------------------------------------\n"

func NewConfigPrinter(param struct {
	fx.In

	Ctx    *app.Context
	Config conf.Config
}) {
	var (
		ctx    = param.Ctx
		config = param.Config
	)
	if config.DB.DSN != "" {
		config.DB.DSN = "[redacted]"
	}
	if config.DB.LogDBDSN != "" {
		config.DB.LogDBDSN = "[redacted]"
	}
	logger.Logger(ctx).Infof("%srunning config is: %s%s", splitter, config.PrintStr(), splitter)
	logger.Logger(ctx).Infof("%scurrent version: \n%s%s", splitter, conf.GetVersion().String(), splitter)
}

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

func NewWireGuardManager(appInstance app.Application) app.WireGuardManager {
	return wg.NewWireGuardManager(appInstance)
}
