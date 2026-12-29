package shared

import (
	"embed"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/VaalaCat/frp-panel/cmd/frpp/agentcmd"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/spf13/cobra"
	"go.uber.org/fx"
)

type CommonArgs = agentcmd.CommonArgs
type agentState = agentcmd.AgentState
type runAgentParam = agentcmd.RunAgentParam

var (
	BuildAgentCommand            = agentcmd.BuildAgentCommand
	SetMasterCommandIfNonePresent = agentcmd.SetMasterCommandIfNonePresent
	SetAgentCommandIfNonePresent  = agentcmd.SetAgentCommandIfNonePresent
	newAgentApp                  = agentcmd.NewAgentApp
	NewAgentCmd                  = agentcmd.NewAgentCmd
	NewJoinCmd                   = agentcmd.NewJoinCmd
	NewServiceCommands           = agentcmd.NewServiceCommands
	NewUpgradeCmd                = agentcmd.NewUpgradeCmd
	NewUpgradeWorkerCmd          = agentcmd.NewUpgradeWorkerCmd
	NewRestartWorkerCmd          = agentcmd.NewRestartWorkerCmd
	NewVersionCmd                = agentcmd.NewVersionCmd
	NewRootCmd                   = agentcmd.NewRootCmd
	NewBaseApp                   = agentcmd.NewBaseApp
	NewLogHookManager            = agentcmd.NewLogHookManager
	NewConfigPrinter             = agentcmd.NewConfigPrinter
	NewContext                   = agentcmd.NewContext
	AddConnectionFlags           = agentcmd.AddConnectionFlags
	AddCommonFlags               = agentcmd.AddCommonFlags
	GetCommonArgs                = agentcmd.GetCommonArgs
	commandConfig                = agentcmd.CommandConfig
	completeAgentAPIConfig       = agentcmd.CompleteAgentAPIConfig
	serviceCommandTarget         = agentcmd.ServiceCommandTarget
	resolveRestartServiceName    = agentcmd.ResolveRestartServiceName
	newRestartCommand            = agentcmd.NewRestartCommand
	newInstallCommand            = agentcmd.NewInstallCommand
	prepareServiceInstall        = agentcmd.PrepareServiceInstall
	resolveUpgradeService        = agentcmd.ResolveUpgradeService
	agentCredentials             = agentcmd.AgentCredentials
	runAgent                     = agentcmd.RunAgent
)

func BuildCommand(fs embed.FS) *cobra.Command {
	cfg := conf.Config{}
	cmds := []*cobra.Command{
		NewMasterCmd(cfg, fs),
		agentcmd.NewAgentCmd(cfg),
		agentcmd.NewJoinCmd(cfg),
		NewDialCmd(cfg),
		agentcmd.NewUpgradeCmd(cfg, ""),
		agentcmd.NewUpgradeWorkerCmd(),
		agentcmd.NewRestartWorkerCmd(),
		agentcmd.NewVersionCmd(),
	}
	return agentcmd.ConfiguredRoot(append(cmds, agentcmd.NewServiceCommands("")...)...)
}

func NewMasterCmd(cfg conf.Config, fs embed.FS) *cobra.Command {
	return &cobra.Command{
		Use:   "master",
		Short: "run frp-panel manager",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := agentcmd.CommandConfig(cmd, cfg)
			opts := []fx.Option{
				fx.StartTimeout(defs.AppStartTimeout),
				applicationMod,
				masterMod,
				fx.Supply(
					cfg,
					fx.Annotate(cfg, fx.ResultTags(`name:"originConfig"`)),
					fs,
				),
				fx.Invoke(agentcmd.NewConfigPrinter),
				fx.Invoke(agentcmd.RunProfiler),
				fx.Invoke(runMaster),
			}

			if !cfg.IsDebug {
				opts = append(opts, fx.NopLogger)
			}

			ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer cancel()
			err := agentcmd.RunApplicationProcess(ctx, fx.New(opts...), defs.MasterServiceName, args)
			var legacyDB *v1DatabaseError
			if errors.As(err, &legacyDB) {
				cmd.SilenceUsage = true
				return legacyDB
			}
			return err
		},
	}
}
