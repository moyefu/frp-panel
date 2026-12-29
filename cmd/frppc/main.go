package main

import (
	"os"

	"github.com/VaalaCat/frp-panel/cmd/frpp/agentcmd"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/fatedier/golib/crypto"
	"github.com/spf13/cobra"
)

func main() {
	conf.SetBinaryType(conf.BinaryTypeAgent)
	crypto.DefaultSalt = "frp"
	logger.InitLogger()
	cobra.MousetrapHelpText = ""

	rootCmd := agentcmd.BuildAgentCommand()

	agentcmd.SetAgentCommandIfNonePresent(rootCmd)
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
