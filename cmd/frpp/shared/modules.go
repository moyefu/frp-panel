package shared

import (
	bizmaster "github.com/VaalaCat/frp-panel/biz/master"
	"github.com/VaalaCat/frp-panel/biz/master/shell"
	"github.com/VaalaCat/frp-panel/biz/master/streamlog"
	"github.com/VaalaCat/frp-panel/biz/master/tunnel"
	"github.com/VaalaCat/frp-panel/cmd/frpp/agentcmd"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/services/rpc"
	"go.uber.org/fx"
)

var (
	agentMod       = agentcmd.AgentMod
	applicationMod = agentcmd.ApplicationMod

	masterMod = fx.Module("cmd.master",
		fx.Provide(
			rpc.NewControlConnections,
			shell.NewPTYMgr,
			tunnel.NewTunnelMgr,
			fx.Annotate(NewGeoIPResolver, fx.ParamTags("", `name:"originConfig"`)),
			NewPermissionManager,
			NewEnforcer,
			conf.GetListener,
			NewDBManager,
			NewWSListener,
			NewMasterTLSConfig,
			streamlog.NewAgentLogManager,
			fx.Annotate(bizmaster.NewRouter, fx.ResultTags(`name:"masterRouter"`)),
			fx.Annotate(NewHTTPMasterService, fx.ResultTags(`name:"httpMasterService"`)),
			fx.Annotate(NewHTTPMasterService, fx.ResultTags(`name:"wsMasterService"`)),
			fx.Annotate(NewTLSMasterService, fx.ResultTags(`name:"tlsMasterService"`)),
			fx.Annotate(NewMux, fx.ResultTags(`name:"tlsMux"`)),
			fx.Annotate(NewHTTPMux, fx.ResultTags(`name:"httpMux"`)),
		),
		fx.Decorate(decorateMasterApp),
	)
)
