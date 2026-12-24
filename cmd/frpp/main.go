package main

import (
	"embed"
	"os"

	"github.com/VaalaCat/frp-panel/cmd/frpp/shared"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/fatedier/golib/crypto"
	"github.com/spf13/cobra"
)

//go:embed all:out
var fs embed.FS

func main() {
	crypto.DefaultSalt = "frp"
	logger.InitLogger()
	cobra.MousetrapHelpText = ""

	rootCmd := shared.BuildCommand(fs)
	shared.SetMasterCommandIfNonePresent(rootCmd)
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
