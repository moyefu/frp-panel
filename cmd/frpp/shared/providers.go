package shared

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	masterwg "github.com/VaalaCat/frp-panel/biz/master/wg"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/frpc"
	"github.com/VaalaCat/frp-panel/services/frps"
	"github.com/VaalaCat/frp-panel/services/geoip"
	"github.com/VaalaCat/frp-panel/services/master"
	"github.com/VaalaCat/frp-panel/services/mux"
	"github.com/VaalaCat/frp-panel/services/rbac"
	"github.com/VaalaCat/frp-panel/services/wg"
	"github.com/VaalaCat/frp-panel/services/workerd"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/VaalaCat/wsgrpc"
	"github.com/casbin/casbin/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"go.uber.org/fx"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"gorm.io/datatypes"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// NewGeoIPResolver 加载 Master 的 GeoIP 库，并在应用停止时结束后台下载。
func NewGeoIPResolver(lc fx.Lifecycle, cfg conf.Config) app.GeoIPResolver {
	// 1. 加载 GeoIP 库并启动可选的后台下载。
	resolver := geoip.NewResolver(cfg.Master.GeoIPDBPath, cfg.Master.GeoIPDBURL, cfg.App.GithubProxyUrl)

	// 2. 注册停止钩子，取消并等待后台下载。
	lc.Append(fx.Hook{
		OnStop: func(context.Context) error {
			return resolver.Close()
		},
	})
	return resolver
}

type decorateMasterAppParam struct {
	fx.In

	AppInstance app.Application
	Connections app.ControlConnections
	GeoIP       app.GeoIPResolver
	PtyMgr      app.ShellPTYMgr
	TunnelMgr   app.TunnelMgr
}

func decorateMasterApp(param decorateMasterAppParam) app.Application {
	appInstance := param.AppInstance
	appInstance.SetControlConnections(param.Connections)
	appInstance.SetGeoIPResolver(param.GeoIP)
	appInstance.SetShellPTYMgr(param.PtyMgr)
	appInstance.SetTunnelMgr(param.TunnelMgr)
	if param.Connections != nil {
		appInstance.SetAgentMetricsCache(master.NewAgentMetricsCache(param.Connections))
		appInstance.SetFRPClientRuntimeCache(frpc.NewFRPClientRuntimeCache(param.Connections))
		appInstance.SetFRPServerRuntimeCache(frps.NewFRPServerRuntimeCache(param.Connections))
		appInstance.SetWorkerRuntimeCache(workerd.NewWorkerRuntimeCache(param.Connections))
	}
	return appInstance
}

// NewDBManager 解析两个数据库目标、开池、迁移，并注册 Master 的路由事件回调。
func NewDBManager(lc fx.Lifecycle, ctx *app.Context, appInstance app.Application) (app.DBManager, error) {
	// 1. 确定核心库的实际位置，再解析统计库。
	cfg := appInstance.GetConfig()
	if cfg.DB.Type == defs.DBTypeSQLite3 {
		if path := conf.SQLiteDatabasePath(cfg.DB.DSN); path != "" {
			if err := utils.EnsureDirectoryExists(path); err != nil {
				logger.Logger(ctx).Warn("cannot prepare core database directory, keeping data in current directory")
				cfg.DB.DSN = strings.Replace(cfg.DB.DSN, path, filepath.Base(path), 1)
			}
		}
	}
	logTarget, err := conf.ResolveLogDatabase(cfg)
	if err != nil {
		return nil, err
	}

	// 2. 分别打开两个连接池，关闭初始化失败的连接。
	sqlLogger := gormlogger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), gormlogger.Config{
		SlowThreshold: 200 * time.Millisecond, LogLevel: gormlogger.Warn, ParameterizedQueries: true,
	})
	coreTarget := conf.DatabaseTarget{Type: cfg.DB.Type, DSN: cfg.DB.DSN}
	core, corePool, err := openDatabase("core", coreTarget, sqlLogger)
	if err != nil {
		return nil, err
	}
	logDB, logPool, err := openDatabase(defs.DBRoleLogDB, logTarget, sqlLogger)
	if err != nil {
		_ = corePool.Close()
		return nil, err
	}

	// 3. 按角色迁移，成功后发布连接并登记退出清理。
	manager := models.NewDBManager(coreTarget.Type)
	manager.SetDB(coreTarget.Type, defs.DBRoleDefault, core)
	manager.SetDB(logTarget.Type, defs.DBRoleLogDB, logDB)
	if err := manager.InitSplit(); err != nil {
		_ = logPool.Close()
		_ = corePool.Close()
		return nil, err
	}
	manager.SetDebug(cfg.IsDebug)
	appInstance.SetConfig(cfg)
	appInstance.SetDBManager(manager)
	lc.Append(fx.Hook{OnStop: func(context.Context) error {
		return errors.Join(logPool.Close(), corePool.Close())
	}})
	registerRouteEventPersistence(ctx, appInstance)
	logger.Logger(ctx).Infof("initialized databases, core: %s, logdb: %s", coreTarget.Type, logTarget.Type)
	return manager, nil
}

// openDatabase 按驱动打开连接，并应用连接池和 SQL 日志设置。
func openDatabase(role string, target conf.DatabaseTarget, sqlLogger gormlogger.Interface) (*gorm.DB, *sql.DB, error) {
	// 1. 选择驱动并准备 SQLite 文件目录。
	var dialector gorm.Dialector
	switch target.Type {
	case defs.DBTypeSQLite3:
		if path := conf.SQLiteDatabasePath(target.DSN); path != "" {
			if err := utils.EnsureDirectoryExists(path); err != nil {
				return nil, nil, fmt.Errorf("%s (%s): prepare database directory failed", role, target.Type)
			}
			if err := checkSQLiteV1Database(role, target); err != nil {
				return nil, nil, err
			}
		}
		dialector = sqlite.Open(target.DSN)
	case defs.DBTypeMysql:
		dialector = mysql.Open(target.DSN)
	case defs.DBTypePostgres:
		dialector = postgres.Open(target.DSN)
	default:
		return nil, nil, fmt.Errorf("%s: unsupported database driver", role)
	}

	// 2. 打开连接池，连接失败时只报告角色与驱动。
	db, err := gorm.Open(dialector, &gorm.Config{Logger: sqlLogger.LogMode(gormlogger.Silent)})
	if err != nil {
		if db != nil {
			if pool, poolErr := db.DB(); poolErr == nil {
				_ = pool.Close()
			}
		}
		return nil, nil, fmt.Errorf("%s (%s): open database failed", role, target.Type)
	}
	pool, err := db.DB()
	if err != nil {
		return nil, nil, fmt.Errorf("%s (%s): get connection pool failed", role, target.Type)
	}
	if target.Type == defs.DBTypeSQLite3 {
		pool.SetMaxOpenConns(1)
	} else if err := checkV1Database(db, role, target); err != nil {
		_ = pool.Close()
		return nil, nil, err
	}
	db.Logger = sqlLogger
	return db, pool, nil
}

// registerRouteEventPersistence 订阅路由状态翻动事件（RouteStateCache.OnChange）并落库为 WGRouteEvent。
// 回调体内只做 DB I/O，不会同步触发同一 network 的重新 plan，符合 RouteStateCache 的 no-reentry 约束。
func registerRouteEventPersistence(ctx *app.Context, appInstance app.Application) {
	appInstance.GetRouteStateCache().OnChange(func(payload any) {
		change, ok := payload.(*wg.RouteChange)
		if !ok {
			return
		}
		sum := models.RouteChangeSummary{}
		for _, e := range change.AddedEdges {
			sum.Added = append(sum.Added, models.EdgeRef{From: uint32(e.From), To: uint32(e.To)})
		}
		for _, e := range change.RemovedEdges {
			sum.Removed = append(sum.Removed, models.EdgeRef{From: uint32(e.From), To: uint32(e.To)})
		}
		ev := &models.WGRouteEvent{
			NetworkID:     change.NetworkID,
			PlanHash:      change.PlanHash,
			ChangeSummary: datatypes.NewJSONType(sum),
		}
		if err := dao.NewQuery(ctx).CreateRouteEvent(ev); err != nil {
			logger.Logger(ctx).WithError(err).Warn("persist route event failed")
		}

		// Task 14: 变更推送——只是给防抖定时器上弦（time.AfterFunc），不会同步重入
		// PlanAllowedIPsWithState/WithLock，符合本回调运行于 per-network 锁内的约束（见
		// routeStateCache.EmitChange 的调用点：services/wg/route_state_cache.go）。
		masterwg.DefaultNotifier.Notify(ctx, change.NetworkID)
	})
}

func NewMasterTLSConfig(ctx *app.Context) *tls.Config {
	return dao.NewMutation(ctx).InitCert(conf.GetCertTemplate(ctx.GetApp().GetConfig()))
}

func NewTLSMasterService(appInstance app.Application, masterTLSConfig *tls.Config) master.MasterService {
	return master.NewMasterService(appInstance, credentials.NewTLS(masterTLSConfig))
}

func NewHTTPMasterService(appInstance app.Application) master.MasterService {
	return master.NewMasterService(appInstance, insecure.NewCredentials())
}

func NewMux(param struct {
	fx.In

	MasterService master.MasterService `name:"tlsMasterService"`
	Router        *gin.Engine          `name:"masterRouter"`
	LisOpt        conf.LisOpt
	TLSCfg        *tls.Config
}) mux.MuxServer {
	return mux.NewMux(param.MasterService.GetServer(), param.Router, param.LisOpt.MuxLis, param.TLSCfg)
}

func NewHTTPMux(param struct {
	fx.In

	MasterService master.MasterService `name:"httpMasterService"`
	Router        *gin.Engine          `name:"masterRouter"`
	LisOpt        conf.LisOpt
}) mux.MuxServer {
	return mux.NewMux(param.MasterService.GetServer(), param.Router, param.LisOpt.ApiLis, nil)
}

func NewWSListener(ctx *app.Context, cfg conf.Config) *wsgrpc.WSListener {
	return wsgrpc.NewWSListener("ws-listener", "wsgrpc", 100)
}

func NewPermissionManager(param struct {
	fx.In

	Enforcer    *casbin.Enforcer
	AppInstance app.Application
}) app.PermissionManager {
	permMgr := rbac.NewPermManager(param.Enforcer)
	param.AppInstance.SetPermManager(permMgr)
	return permMgr
}

func NewEnforcer(param struct {
	fx.In

	Ctx         *app.Context
	DBmanager   app.DBManager
	AppInstance app.Application
}) *casbin.Enforcer {
	e, err := rbac.InitializeCasbin(param.Ctx, param.DBmanager.GetDefaultDB())
	if err != nil {
		logger.Logger(param.Ctx).WithError(err).Fatal("initialize casbin failed")
	}
	param.AppInstance.SetEnforcer(e)
	return e
}
