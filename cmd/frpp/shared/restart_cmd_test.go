package shared

import (
	"embed"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/utils"
)

func TestBuildCommandsRegisterRestartAndWorker(t *testing.T) {
	var fs embed.FS

	for _, tc := range []struct {
		name string
		root func() (string, bool, error)
	}{
		{
			name: "combined",
			root: func() (string, bool, error) {
				root := BuildCommand(fs)
				restartCmd, _, err := root.Find([]string{"restart"})
				if err != nil || restartCmd == nil || restartCmd.Name() != "restart" {
					return "", false, err
				}
				workerCmd, _, err := root.Find([]string{utils.RestartWorkerSubcommand})
				if err != nil || workerCmd == nil {
					return "", false, err
				}
				return workerCmd.Name(), workerCmd.Hidden, nil
			},
		},
		{
			name: "agent",
			root: func() (string, bool, error) {
				root := BuildAgentCommand()
				restartCmd, _, err := root.Find([]string{"restart"})
				if err != nil || restartCmd == nil || restartCmd.Name() != "restart" {
					return "", false, err
				}
				workerCmd, _, err := root.Find([]string{utils.RestartWorkerSubcommand})
				if err != nil || workerCmd == nil {
					return "", false, err
				}
				return workerCmd.Name(), workerCmd.Hidden, nil
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workerName, hidden, err := tc.root()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if workerName != utils.RestartWorkerSubcommand {
				t.Fatalf("expected worker %q, got %q", utils.RestartWorkerSubcommand, workerName)
			}
			if !hidden {
				t.Fatalf("expected %q to be hidden", utils.RestartWorkerSubcommand)
			}
		})
	}
}

func TestResolveRestartServiceName(t *testing.T) {
	cases := []struct {
		name        string
		args        []string
		defaultRole string
		override    string
		want        string
		wantErr     bool
	}{
		{name: "combined master", args: []string{"master"}, want: defs.MasterServiceName},
		{name: "combined agent", args: []string{"agent"}, want: defs.AgentServiceName},
		{name: "combined missing role", args: nil, wantErr: true},
		{name: "combined override", args: nil, override: "custom-svc", want: "custom-svc"},
		{name: "agent default", args: nil, defaultRole: "agent", want: defs.AgentServiceName},
		{name: "agent explicit", args: []string{"agent"}, defaultRole: "agent", want: defs.AgentServiceName},
		{name: "agent rejects master", args: []string{"master"}, defaultRole: "agent", wantErr: true},
		{name: "agent override", args: nil, defaultRole: "agent", override: "custom-agent", want: "custom-agent"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveRestartServiceName(tc.args, tc.defaultRole, tc.override)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRestartCmdParsesFlags(t *testing.T) {
	cmd := newRestartCommand("agent")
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
