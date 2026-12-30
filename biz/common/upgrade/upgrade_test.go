package upgrade

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// launchctlServiceTarget 决定 kickstart 的 domain-target:root(euid 0)= system 守护,
// 非 root = 该用户的 gui/<uid> agent。frpp 以 root 安装,所以生产路径走 system/frpp。
func TestLaunchctlServiceTarget(t *testing.T) {
	cases := []struct {
		name string
		svc  string
		euid int
		uid  int
		want string
	}{
		{name: "root -> system 域(frpp 真实场景)", svc: "frpp", euid: 0, uid: 0, want: "system/frpp"},
		{name: "非 root -> gui/<uid> 域", svc: "frpp", euid: 501, uid: 501, want: "gui/501/frpp"},
		{name: "服务名两侧空白被 trim", svc: "  frpp  ", euid: 0, uid: 0, want: "system/frpp"},
		{name: "root 判定看 euid 而非 uid(sudo 提权)", svc: "frpp", euid: 0, uid: 501, want: "system/frpp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := launchctlServiceTarget(tc.svc, tc.euid, tc.uid); got != tc.want {
				t.Fatalf("launchctlServiceTarget(%q, euid=%d, uid=%d) = %q, want %q",
					tc.svc, tc.euid, tc.uid, got, tc.want)
			}
		})
	}
}

func TestValidateResolvedTargetPath(t *testing.T) {
	require.NoError(t, validateResolvedTargetPath("/data/frpp/frp-panel-agent"))
	require.ErrorContains(t, validateResolvedTargetPath("/data/frpp/.nfs000000000000077a00000001"), "NFS silly-rename")
	require.ErrorContains(t, validateResolvedTargetPath("/usr/local/bin/frp-panel-agent (deleted)"), "unlinked/replaced")
	// Explicit target path bypasses implicit check.
	got, err := resolveTargetPath("/data/frpp/.nfs-explicit-test")
	require.NoError(t, err)
	require.Contains(t, got, ".nfs-explicit-test")
}

type helperSubprocessRecord struct {
	PID     int      `json:"pid"`
	Args    []string `json:"args"`
	WorkDir string   `json:"work_dir"`
	EnvVal  string   `json:"env_val"`
}

func TestDirectRestartHelperProcess(t *testing.T) {
	mode := os.Getenv("FRPP_TEST_HELPER_MODE")
	if mode == "" {
		return
	}
	switch mode {
	case "old":
		time.Sleep(10 * time.Second)
	case "new":
		outPath := os.Getenv("FRPP_TEST_HELPER_OUT")
		cwd, _ := os.Getwd()
		rec := helperSubprocessRecord{
			PID:     os.Getpid(),
			Args:    os.Args[1:],
			WorkDir: cwd,
			EnvVal:  os.Getenv("FRPP_TEST_MARKER"),
		}
		b, _ := json.Marshal(rec)
		if outPath != "" {
			_ = os.WriteFile(outPath, b, 0644)
		}
		time.Sleep(1500 * time.Millisecond)
	}
	os.Exit(0)
}

func TestRunDirectRestartWorker(t *testing.T) {
	tmp := t.TempDir()
	workDir := filepath.Join(tmp, "work")
	launchDir := filepath.Join(tmp, "launch")
	require.NoError(t, os.MkdirAll(workDir, 0755))
	require.NoError(t, os.MkdirAll(launchDir, 0755))

	// Copy the test binary itself so verifyBinary accepts it and the restarted process runs TestDirectRestartHelperProcess.
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	selfExe, err := os.Executable()
	require.NoError(t, err)
	targetExe := filepath.Join(tmp, "fake-agent"+ext)
	stagedExe := stagePathForTarget(targetExe)
	require.NoError(t, copyFile(selfExe, targetExe, 0755))
	require.NoError(t, copyFile(selfExe, stagedExe, 0755))

	// Spawn a fake "old" process.
	oldCmd := exec.Command(selfExe, "-test.run=^TestDirectRestartHelperProcess$")
	oldCmd.Env = append(os.Environ(), "FRPP_TEST_HELPER_MODE=old")
	require.NoError(t, oldCmd.Start())
	oldPID := oldCmd.Process.Pid
	t.Cleanup(func() {
		if oldCmd.Process != nil {
			_ = oldCmd.Process.Kill()
			_, _ = oldCmd.Process.Wait()
		}
	})

	// On Windows, let the old process exit slightly after worker starts polling so stopProcessGracefully finishes cleanly.
	if runtime.GOOS == "windows" {
		go func() {
			time.Sleep(700 * time.Millisecond)
			_ = oldCmd.Process.Kill()
		}()
	}

	outFile := filepath.Join(tmp, "new-proc.json")
	args := []string{"-test.run=^TestDirectRestartHelperProcess$"}
	env := append(os.Environ(),
		"FRPP_TEST_HELPER_MODE=new",
		"FRPP_TEST_HELPER_OUT="+outFile,
		"FRPP_TEST_MARKER=preserved-secret-123",
	)
	dr := &DirectRestartPlan{
		OldPID:             oldPID,
		Executable:         targetExe,
		Args:               args,
		WorkDir:            launchDir,
		Env:                env,
		ReplaceBeforeStart: true,
	}
	planFile, err := writePlanWithDirectRestart(workDir, Options{
		TargetPath:     targetExe,
		WorkDir:        workDir,
		Backup:         true,
		RestartService: true,
	}, dr)
	require.NoError(t, err)

	err = RunWorker(context.Background(), planFile)
	require.NoError(t, err)

	// Plan file must be cleaned up after completion.
	_, statErr := os.Stat(planFile)
	require.True(t, os.IsNotExist(statErr), "plan.json should be deleted after worker runs")

	// Status should report success.
	st, _, err := ReadStatus(workDir)
	require.NoError(t, err)
	require.True(t, st.Success)

	// Wait briefly for the spawned process to write its record.
	var rec helperSubprocessRecord
	require.Eventually(t, func() bool {
		raw, readErr := os.ReadFile(outFile)
		if readErr != nil {
			return false
		}
		return json.Unmarshal(raw, &rec) == nil && rec.PID > 0
	}, 3*time.Second, 50*time.Millisecond)

	require.NotEqual(t, oldPID, rec.PID)
	require.Equal(t, args, rec.Args)
	require.Equal(t, launchDir, rec.WorkDir)
	require.Equal(t, "preserved-secret-123", rec.EnvVal)
}

func TestShouldUseUpgraderService(t *testing.T) {
	require.True(t, shouldUseUpgraderService("linux", restartModeService, RuntimeEnv{ServiceManager: "systemd"}))
	require.False(t, shouldUseUpgraderService("linux", restartModeService, RuntimeEnv{ServiceManager: "procd"}))
	require.False(t, shouldUseUpgraderService("linux", restartModeService, RuntimeEnv{ServiceManager: "sysvinit"}))
	require.False(t, shouldUseUpgraderService("linux", restartModeService, RuntimeEnv{ServiceManager: "openrc"}))
	require.False(t, shouldUseUpgraderService("linux", restartModeDirect, RuntimeEnv{ServiceManager: "systemd"}))
	require.False(t, shouldUseUpgraderService("darwin", restartModeService, RuntimeEnv{ServiceManager: "launchd"}))
}
