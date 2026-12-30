package agentcmd

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/spf13/cobra"
)

func NewAgentCmd(cfg conf.Config) *cobra.Command {
	cmd := &cobra.Command{
		Use: "agent", Short: "run an agent connected to the master", SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			commonArgs, err := GetCommonArgs(cmd)
			if err != nil {
				return err
			}
			ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer cancel()
			upgrade.SetGracefulShutdownFunc(cancel)
			defer upgrade.SetGracefulShutdownFunc(nil)
			config, err := prepareAgentConfig(ctx, CommandConfig(cmd, cfg), commonArgs)
			if err != nil {
				return err
			}
			return RunAgentProcess(ctx, config, args)
		},
	}
	AddCommonFlags(cmd)
	cmd.Flags().String("state-file", "", "agent identity file (default: user config directory/frpp/agent.json)")
	return cmd
}
