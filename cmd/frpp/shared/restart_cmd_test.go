package shared

import (
	"embed"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/utils"
)

func TestBuildCommandRegistersRestartAndWorker(t *testing.T) {
	var fs embed.FS
	root := BuildCommand(fs)

	restartCmd, _, err := root.Find([]string{"restart"})
	if err != nil || restartCmd == nil || restartCmd.Name() != "restart" {
		t.Fatalf("expected restart subcommand to be registered, got cmd=%v err=%v", restartCmd, err)
	}

	workerCmd, _, err := root.Find([]string{utils.RestartWorkerSubcommand})
	if err != nil || workerCmd == nil || workerCmd.Name() != utils.RestartWorkerSubcommand {
		t.Fatalf("expected %s subcommand to be registered, got cmd=%v err=%v", utils.RestartWorkerSubcommand, workerCmd, err)
	}
	if !workerCmd.Hidden {
		t.Fatalf("expected %s to be hidden", utils.RestartWorkerSubcommand)
	}
}

func TestRestartCmdParsesFlags(t *testing.T) {
	cmd := NewRestartServiceCmd()
	err := cmd.ParseFlags([]string{
		"--service-name", "custom-frpp",
		"--wait",
		"--sync",
		"--delay", "250ms",
		"--log-file", "/tmp/custom-restart.log",
	})
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	svcName, _ := cmd.Flags().GetString("service-name")
	if svcName != "custom-frpp" {
		t.Fatalf("unexpected service-name: %q", svcName)
	}
	wait, _ := cmd.Flags().GetBool("wait")
	if !wait {
		t.Fatal("expected wait=true")
	}
	syncFlag, _ := cmd.Flags().GetBool("sync")
	if !syncFlag {
		t.Fatal("expected sync=true")
	}
	delay, _ := cmd.Flags().GetDuration("delay")
	if delay != 250*time.Millisecond {
		t.Fatalf("unexpected delay: %v", delay)
	}
	logFile, _ := cmd.Flags().GetString("log-file")
	if logFile != "/tmp/custom-restart.log" {
		t.Fatalf("unexpected log-file: %q", logFile)
	}
}
