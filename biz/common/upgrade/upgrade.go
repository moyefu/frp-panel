package upgrade

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/kardianos/service"
)

const upgraderServiceName = "frpp-upgrader-v02"

var (
	detectRuntimeEnvFunc         = DetectRuntimeEnv
	isSystemServiceInstalledFunc = utils.IsSystemServiceInstalled
	currentPIDFunc               = os.Getpid
	scheduleSelfShutdownFunc     = func(d time.Duration) { time.AfterFunc(d, triggerGracefulShutdown) }
)

type restartMode int

const (
	restartModeNone restartMode = iota
	restartModeService
	restartModeDirect
)

func resolveRestartMode(goos string, opt Options, env RuntimeEnv, pid int, isServiceInstalled func(string) bool) (restartMode, error) {
	if !opt.RestartService {
		return restartModeNone, nil
	}
	serviceName := strings.TrimSpace(opt.ServiceName)
	if serviceName != "" && env.HasServiceManager && env.LaunchMode != "direct" {
		if isServiceInstalled != nil && isServiceInstalled(serviceName) {
			return restartModeService, nil
		}
	}
	if goos == "linux" && env.IsContainer && pid == 1 {
		runtimeName := strings.TrimSpace(env.ContainerRuntime)
		if runtimeName == "" {
			runtimeName = "container"
		}
		return restartModeNone, fmt.Errorf("running as %s container PID 1 without a system service manager: please update the container image instead, or disable restart_service to replace the binary in-place", runtimeName)
	}
	return restartModeDirect, nil
}

type StartResult struct {
	Dispatched      bool
	PlanPath        string
	UpgraderService string
}

// Start 执行升级（非 Windows：直接替换不影响当前进程；Windows：启动 worker 完成替换/服务控制）
func Start(ctx context.Context, opt Options) error {
	_, err := StartWithResult(ctx, opt)
	return err
}

func StartWithResult(ctx context.Context, opt Options) (res StartResult, retErr error) {
	if ctx == nil {
		ctx = context.Background()
	}

	startedAt := time.Now().UnixMilli()
	var currentDownloadURL string
	emit := func(p Progress) {
		if opt.OnProgress == nil {
			return
		}
		if p.TargetVersion == "" {
			p.TargetVersion = strings.TrimSpace(opt.Version)
		}
		if p.DownloadURL == "" {
			p.DownloadURL = currentDownloadURL
		}
		if p.StartedAtMs == 0 {
			p.StartedAtMs = startedAt
		}
		p.UpdatedAtMs = time.Now().UnixMilli()
		opt.OnProgress(p)
	}
	defer func() {
		if retErr != nil {
			emit(Progress{
				Phase:        PhaseFailed,
				Error:        retErr.Error(),
				FinishedAtMs: time.Now().UnixMilli(),
			})
		}
	}()

	// 关键诊断信息：帮助确认“到底执行的是哪个 frp-panel 二进制”
	exePath, _ := os.Executable()
	realExe := exePath
	if rp, err := filepath.EvalSymlinks(exePath); err == nil && len(rp) > 0 {
		realExe = rp
	}
	if abs, err := filepath.Abs(realExe); err == nil {
		realExe = abs
	}

	target, err := resolveTargetPath(opt.TargetPath)
	if err != nil {
		return StartResult{}, err
	}
	opt.TargetPath = target
	if len(strings.TrimSpace(opt.Version)) == 0 {
		opt.Version = "latest"
	}
	if len(opt.WorkDir) == 0 {
		opt.WorkDir = defaultWorkDir()
	}

	unlock, err := lock(opt.WorkDir)
	if err != nil {
		return StartResult{}, err
	}
	defer unlock()

	if err := utils.EnsureDirectoryExists(opt.TargetPath); err != nil {
		return StartResult{}, fmt.Errorf("ensure target directory failed: %w", err)
	}

	downloadURL, err := buildDownloadURL(opt)
	if err != nil {
		return StartResult{}, err
	}
	currentDownloadURL = downloadURL
	runtimeEnv := detectRuntimeEnvFunc()
	mode, err := resolveRestartMode(runtime.GOOS, opt, runtimeEnv, currentPIDFunc(), isSystemServiceInstalledFunc)
	if err != nil {
		return StartResult{}, err
	}
	emit(Progress{Phase: PhaseStarting, DownloadURL: downloadURL})

	logger.Logger(ctx).Infof("upgrade: executable=%s, target=%s, restart_mode=%d, restart_service=%v, service_name=%s",
		realExe, opt.TargetPath, mode, opt.RestartService, strings.TrimSpace(opt.ServiceName))
	logger.Logger(ctx).Infof("upgrade: downloading version [%s], url: %s", opt.Version, downloadURL)
	downloadStart := time.Now()
	var lastEmit time.Time
	tmpPath, err := utils.DownloadFileWithProgress(ctx, downloadURL, strings.TrimSpace(opt.HTTPProxy), func(downloaded, total int64) {
		now := time.Now()
		final := total > 0 && downloaded >= total
		if !final && !lastEmit.IsZero() && now.Sub(lastEmit) < 400*time.Millisecond {
			return
		}
		lastEmit = now
		percent := -1
		if total > 0 {
			percent = int((downloaded * 100) / total)
			if percent > 100 {
				percent = 100
			}
		}
		var speed int64
		if elapsed := now.Sub(downloadStart).Seconds(); elapsed > 0.1 {
			speed = int64(float64(downloaded) / elapsed)
		}
		emit(Progress{
			Phase:            PhaseDownloading,
			DownloadedBytes:  downloaded,
			TotalBytes:       total,
			SpeedBytesPerSec: speed,
			Percent:          percent,
		})
	})
	if err != nil {
		return StartResult{}, fmt.Errorf("download failed: %w", err)
	}

	// stage 到目标目录附近，避免跨文件系统 rename 问题
	emit(Progress{Phase: PhaseStaging, Percent: 100})
	staged := stagePathForTarget(opt.TargetPath)
	_ = os.Remove(staged)
	if err := copyFile(tmpPath, staged, 0755); err != nil {
		return StartResult{}, fmt.Errorf("stage new binary failed: %w", err)
	}
	_ = os.Chmod(staged, 0755)

	emit(Progress{Phase: PhaseVerifying, Percent: 100})
	if err := verifyBinary(staged); err != nil {
		_ = os.Remove(staged)
		return StartResult{}, err
	}

	// Linux 服务托管场景：
	// - systemd：必须通过独立 oneshot upgrader service 避开 cgroup KillMode=control-group 杀子进程。
	// - 非 systemd（OpenWrt procd / SysVinit / OpenRC / runit / s6）：直接 setsid 拉起脱离进程，避免在 /etc/init.d 残留临时服务。
	if runtime.GOOS == "linux" && mode == restartModeService {
		planPath, err := writePlan(opt.WorkDir, opt)
		if err != nil {
			return StartResult{}, err
		}
		emit(Progress{Phase: PhaseRestarting, Percent: 100})
		if shouldUseUpgraderService(runtime.GOOS, mode, runtimeEnv) {
			logger.Logger(ctx).Infof("upgrade: plan created at %s, dispatching upgrader service: %s", planPath, upgraderServiceName)
			if err := ensureUpgraderService(ctx, planPath); err != nil {
				return StartResult{}, err
			}
			// 异步：此处返回后 remoteshell 可以立刻得到响应；真正 stop/restart 将由 upgrader 完成
			return StartResult{Dispatched: true, PlanPath: planPath, UpgraderService: upgraderServiceName}, nil
		}
		logger.Logger(ctx).Infof("upgrade: plan created at %s, spawning detached worker for non-systemd service %s", planPath, opt.ServiceName)
		if err := spawnWorker(staged, planPath); err != nil {
			_ = os.Remove(planPath)
			return StartResult{}, fmt.Errorf("start upgrade worker failed: %w", err)
		}
		return StartResult{Dispatched: true, PlanPath: planPath}, nil
	}

	// 直接进程自升级（Windows：由独立拷贝出的 worker 停旧进程→替换→用原参数重启）
	if runtime.GOOS == "windows" && mode == restartModeDirect {
		workerExe := filepath.Join(opt.WorkDir, "frpp-upgrade-worker.exe")
		_ = os.Remove(workerExe)
		if err := copyFile(staged, workerExe, 0755); err != nil {
			return StartResult{}, fmt.Errorf("prepare upgrade worker failed: %w", err)
		}
		cwd, _ := os.Getwd()
		dr := &DirectRestartPlan{
			OldPID:             currentPIDFunc(),
			Executable:         opt.TargetPath,
			Args:               append([]string(nil), os.Args[1:]...),
			WorkDir:            cwd,
			Env:                os.Environ(),
			ReplaceBeforeStart: true,
		}
		planPath, err := writePlanWithDirectRestart(opt.WorkDir, opt, dr)
		if err != nil {
			return StartResult{}, err
		}
		emit(Progress{Phase: PhaseRestarting, Percent: 100})
		if err := spawnWorkerWithStdio(workerExe, planPath, true); err != nil {
			_ = os.Remove(planPath)
			return StartResult{}, fmt.Errorf("start upgrade worker failed: %w", err)
		}
		logger.Logger(ctx).Info("upgrade worker started (windows direct restart). shutting down current process to unlock executable")
		scheduleSelfShutdownFunc(500 * time.Millisecond)
		return StartResult{Dispatched: true, PlanPath: planPath}, nil
	}

	// Windows 服务托管或不重启场景：用独立 worker 完成替换/服务控制
	if runtime.GOOS == "windows" {
		if mode != restartModeService {
			opt.RestartService = false
			opt.ServiceName = ""
		}
		workerExe := filepath.Join(opt.WorkDir, "frpp-upgrade-worker.exe")
		_ = os.Remove(workerExe)
		if err := copyFile(staged, workerExe, 0755); err != nil {
			workerExe = mustExecutablePath()
		}
		planPath, err := writePlan(opt.WorkDir, opt)
		if err != nil {
			return StartResult{}, err
		}
		emit(Progress{Phase: PhaseRestarting, Percent: 100})
		// 让 worker 复用已 stage 的文件：约定 staged 固定为 targetPath+".new"
		if err := spawnWorker(workerExe, planPath); err != nil {
			return StartResult{}, fmt.Errorf("start upgrade worker failed: %w", err)
		}
		logger.Logger(ctx).Info("upgrade worker started (windows). it will stop/replace/start service in background if configured")
		return StartResult{Dispatched: true, PlanPath: planPath, UpgraderService: ""}, nil
	}

	// 非 Windows：当前进程可以继续运行，替换不会影响当前运行实例
	emit(Progress{Phase: PhaseReplacing, Percent: 100})
	var backupPath string
	if opt.Backup {
		backupPath, err = backupExisting(opt.TargetPath)
		if err != nil {
			return StartResult{}, err
		}
	}

	if err := replaceFile(staged, opt.TargetPath); err != nil {
		// 回滚
		if len(backupPath) > 0 {
			_ = replaceFile(backupPath, opt.TargetPath)
		}
		return StartResult{}, fmt.Errorf("replace executable failed: %w", err)
	}

	logger.Logger(ctx).Infof("upgrade: binary replaced successfully: %s", opt.TargetPath)

	if mode == restartModeDirect {
		cwd, _ := os.Getwd()
		dr := &DirectRestartPlan{
			OldPID:             currentPIDFunc(),
			Executable:         opt.TargetPath,
			Args:               append([]string(nil), os.Args[1:]...),
			WorkDir:            cwd,
			Env:                os.Environ(),
			ReplaceBeforeStart: false,
		}
		planPath, err := writePlanWithDirectRestart(opt.WorkDir, opt, dr)
		if err != nil {
			return StartResult{}, err
		}
		emit(Progress{Phase: PhaseRestarting, Percent: 100})
		if err := spawnWorkerWithStdio(opt.TargetPath, planPath, true); err != nil {
			_ = os.Remove(planPath)
			return StartResult{}, fmt.Errorf("start direct restart worker failed: %w", err)
		}
		logger.Logger(ctx).Infof("upgrade: direct restart worker spawned for pid %d -> %s", dr.OldPID, dr.Executable)
		return StartResult{Dispatched: true, PlanPath: planPath}, nil
	}

	if mode == restartModeService && len(strings.TrimSpace(opt.ServiceName)) > 0 {
		logger.Logger(ctx).Infof("upgrade: restarting service: %s", opt.ServiceName)
		emit(Progress{Phase: PhaseRestarting, Percent: 100})
		res, err := restartUpgradedService(ctx, opt)
		if err != nil {
			// 二进制已经替换成功，这里的重启失败不应导致整体 upgrade 失败（尤其是非 root 场景）
			logger.Logger(ctx).WithError(err).Warnf("restart service failed, please restart manually or run with sudo: %s", opt.ServiceName)
			emit(Progress{Phase: PhaseSucceeded, Percent: 100, Message: err.Error(), FinishedAtMs: time.Now().UnixMilli()})
			return StartResult{}, nil
		}
		if res.Dispatched {
			return StartResult{Dispatched: true}, nil
		}
	}

	emit(Progress{Phase: PhaseSucceeded, Percent: 100, FinishedAtMs: time.Now().UnixMilli()})
	return StartResult{Dispatched: false, PlanPath: "", UpgraderService: ""}, nil
}

// restartUpgradedService restarts the frpp service after its binary was replaced in place.
//
// On darwin the frpp daemon upgrades itself in-process, and kardianos' Restart runs
// `launchctl unload` then `load`: the unload TEARS DOWN the LaunchDaemon job and kills
// THIS process before load runs, so the service never comes back — and because the job
// is gone, its KeepAlive can no longer relaunch it. That is the bug.
//
// `launchctl kickstart -k` kills the running instance WITHOUT unloading the job. The
// kickstart's own launchctl is a child of the daemon and gets killed together with it,
// so the explicit restart may not complete; but since the job stays registered and the
// frpp LaunchDaemon is installed with KeepAlive=true (kardianos default), launchd
// relaunches it from the same path — now the replaced binary. Downtime is sub-second
// once the daemon has been up past launchd's ~10s respawn throttle. Verified on macOS 26.
//
// Other platforms keep the kardianos path (Linux uses the external upgrader worker above
// and never reaches here).
func restartUpgradedService(ctx context.Context, opt Options) (utils.RestartResult, error) {
	name := strings.TrimSpace(opt.ServiceName)
	if runtime.GOOS == "darwin" {
		return utils.RestartResult{}, darwinKickstartService(ctx, name)
	}
	return utils.RestartSystemService(ctx, utils.RestartOptions{
		ServiceName: name,
		Delay:       utils.DefaultRestartDelay,
		ExePath:     opt.TargetPath,
	})
}

func darwinKickstartService(ctx context.Context, name string) error {
	target := launchctlServiceTarget(name, os.Geteuid(), os.Getuid())
	logger.Logger(ctx).Infof("upgrade: launchctl kickstart -k %s", target)
	out, err := exec.CommandContext(ctx, "launchctl", "kickstart", "-k", target).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl kickstart -k %s failed: %w, output: %s",
			target, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// launchctlServiceTarget builds the launchctl domain-target for a service. System
// LaunchDaemons (root install) live in the "system" domain; a per-user LaunchAgent lives
// in "gui/<uid>". frpp installs as a root daemon, so an euid of 0 maps to system.
func launchctlServiceTarget(name string, euid, uid int) string {
	domain := "system"
	if euid != 0 {
		domain = fmt.Sprintf("gui/%d", uid)
	}
	return domain + "/" + strings.TrimSpace(name)
}

func shouldUseUpgraderService(goos string, mode restartMode, env RuntimeEnv) bool {
	return goos == "linux" && mode == restartModeService && env.ServiceManager == "systemd"
}

func cleanupLegacyUpgraderInitScript() {
	if runtime.GOOS != "linux" {
		return
	}
	_ = os.Remove(filepath.Join("/etc/init.d", upgraderServiceName))
	for _, pattern := range []string{
		filepath.Join("/etc/rc.d", "*"+upgraderServiceName),
		filepath.Join("/etc/rc*.d", "*"+upgraderServiceName),
	} {
		if matches, err := filepath.Glob(pattern); err == nil {
			for _, m := range matches {
				_ = os.Remove(m)
			}
		}
	}
}

func ensureUpgraderService(ctx context.Context, planPath string) error {
	// 统一使用 kardianos/service：兼容非 systemd 的 Linux（upstart/sysv/openrc）
	// 对 systemd：通过 SystemdScript/Restart 选项，避免 Restart=always 导致无限重启，
	// 并用 ConditionPathExists 防止 enable 后开机自启误触发升级。

	args := []string{"__upgrade-worker", "--plan", planPath}

	opts := service.KeyValue{
		// 默认 systemd 脚本会 Restart=always 且 install 会 enable，这会导致无限重启。
		// 我们定制为 oneshot + Restart=no + ConditionPathExists(plan)。
		"SystemdScript": systemdUpgraderScript(planPath),
		"Restart":       "no",
	}

	// 修复/覆盖旧 unit：stop + uninstall（忽略错误）后 install + start
	_ = utils.ControlSystemServiceWithOptions(upgraderServiceName, args, "stop", func() {}, opts)
	_ = utils.ControlSystemServiceWithOptions(upgraderServiceName, args, "uninstall", func() {}, opts)
	if err := utils.ControlSystemServiceWithOptions(upgraderServiceName, args, "install", func() {}, opts); err != nil {
		// 如果 install 因为已存在等原因失败，再尝试直接 start
		logger.Logger(ctx).WithError(err).Warn("upgrade: upgrader install failed, try start directly")
	}
	return utils.ControlSystemServiceWithOptions(upgraderServiceName, args, "start", func() {}, opts)
}

func systemdUpgraderScript(planPath string) string {
	// 注意：这是 kardianos/service 的 systemd 模板文本，会被当作 text/template 解析，
	// 因此我们保留 {{.Path}} / {{.Arguments}} 等占位符，只把 planPath 写死进 ConditionPathExists。
	return fmt.Sprintf(`[Unit]
Description=frp-panel upgrader (oneshot)
ConditionFileIsExecutable={{.Path|cmdEscape}}
ConditionPathExists=%s

[Service]
Type=oneshot
ExecStart={{.Path|cmdEscape}}{{range .Arguments}} {{.|cmd}}{{end}}
{{if .WorkingDirectory}}WorkingDirectory={{.WorkingDirectory|cmdEscape}}{{end}}
Restart=no

[Install]
WantedBy=multi-user.target
`, planPath)
}

func mustExecutablePath() string {
	p, _ := os.Executable()
	if real, err := filepath.EvalSymlinks(p); err == nil && len(real) > 0 {
		p = real
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return p
}

// RunWorker 执行升级计划（给隐藏命令 __upgrade-worker 调用）
func RunWorker(ctx context.Context, planPath string) error {
	if ctx == nil {
		ctx = context.Background()
	}

	// upgrader service 可能在 boot 或无 plan 时被启动：此时直接退出，保证不会误停 frpp
	if _, err := os.Stat(planPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	p, err := readPlan(planPath)
	if err != nil {
		return err
	}
	opt := p.Options

	if p.DirectRestart != nil {
		defer os.Remove(planPath)
		return runDirectRestartWorker(ctx, opt, p.DirectRestart)
	}

	target, err := resolveTargetPath(opt.TargetPath)
	if err != nil {
		return err
	}
	opt.TargetPath = target

	// worker 假设 staged 固定为 targetPath+".new"
	staged := stagePathForTarget(opt.TargetPath)
	if err := verifyBinary(staged); err != nil {
		_ = os.Remove(staged)
		_ = writeStatus(opt.WorkDir, false, err.Error())
		return err
	}

	if opt.RestartService && len(strings.TrimSpace(opt.ServiceName)) > 0 {
		if runtime.GOOS == "linux" {
			time.Sleep(400 * time.Millisecond)
		}
		// stop（这一步会导致 remoteshell 断开，但 worker 在独立 service/session 里执行，不会被一起杀掉）
		if err := utils.ControlSystemService(opt.ServiceName, opt.ServiceArgs, "stop", func() {}); err != nil {
			_ = writeStatus(opt.WorkDir, false, err.Error())
			return err
		}
	}

	// replace：必须避免打开/truncate target（会触发 ETXTBSY），优先用 rename（staged 与 target 同目录）
	if err := replaceStagedToTarget(ctx, staged, opt.TargetPath, opt.Backup); err != nil {
		_ = writeStatus(opt.WorkDir, false, err.Error())
		return err
	}

	if opt.RestartService && len(strings.TrimSpace(opt.ServiceName)) > 0 {
		if err := utils.ControlSystemService(opt.ServiceName, opt.ServiceArgs, "start", func() {}); err != nil {
			_ = writeStatus(opt.WorkDir, false, err.Error())
			return err
		}
		cleanupLegacyUpgraderInitScript()
	}

	_ = os.Remove(planPath) // 完成后清理 plan，避免开机自启误触发
	_ = writeStatus(opt.WorkDir, true, "ok")
	return nil
}

func runDirectRestartWorker(ctx context.Context, opt Options, dr *DirectRestartPlan) error {
	target, err := resolveTargetPath(opt.TargetPath)
	if err != nil {
		_ = writeStatus(opt.WorkDir, false, err.Error())
		return err
	}
	opt.TargetPath = target

	time.Sleep(400 * time.Millisecond)

	if err := stopProcessGracefully(dr.OldPID, 15*time.Second); err != nil {
		_ = writeStatus(opt.WorkDir, false, err.Error())
		return err
	}

	if dr.ReplaceBeforeStart {
		staged := stagePathForTarget(opt.TargetPath)
		if err := verifyBinary(staged); err != nil {
			_ = os.Remove(staged)
			_ = writeStatus(opt.WorkDir, false, err.Error())
			return err
		}
		if err := replaceStagedToTarget(ctx, staged, opt.TargetPath, opt.Backup); err != nil {
			_ = writeStatus(opt.WorkDir, false, err.Error())
			return err
		}
	}

	exe := dr.Executable
	if len(exe) == 0 {
		exe = opt.TargetPath
	}
	argv := append([]string{exe}, dr.Args...)
	newPID, err := spawnDetachedProcess(exe, argv, dr.WorkDir, dr.Env, true)
	if err != nil {
		_ = writeStatus(opt.WorkDir, false, fmt.Sprintf("restart process failed: %v", err))
		return err
	}

	time.Sleep(500 * time.Millisecond)
	if !isProcessAlive(newPID) {
		err := fmt.Errorf("restarted process (pid %d) exited immediately", newPID)
		_ = writeStatus(opt.WorkDir, false, err.Error())
		return err
	}

	_ = writeStatus(opt.WorkDir, true, "ok")
	return nil
}

func replaceStagedToTarget(ctx context.Context, staged, target string, backup bool) error {
	_ = ctx
	if len(staged) == 0 || len(target) == 0 {
		return fmt.Errorf("staged/target is empty")
	}

	if runtime.GOOS == "windows" {
		// Windows：需要在 service stop 后才能动目标文件，且 rename 覆盖通常不允许
		deadline := time.Now().Add(60 * time.Second)
		var backupPath string
		for {
			if time.Now().After(deadline) {
				return fmt.Errorf("timeout waiting target file unlock: %s", target)
			}

			if backup && len(backupPath) == 0 {
				backupPath = target + ".bak"
				_ = os.Remove(backupPath)
				_ = os.Rename(target, backupPath)
			} else if !backup {
				_ = os.Remove(target)
			}

			if err := os.Rename(staged, target); err != nil {
				time.Sleep(500 * time.Millisecond)
				continue
			}
			return nil
		}
	}

	// Unix-like：rename 覆盖是原子操作，且不受正在运行的旧 binary 影响（不会触发 ETXTBSY）
	if backup {
		backupPath := target + ".bak"
		_ = os.Remove(backupPath)
		// 备份采用 rename，避免 open/truncate
		_ = os.Rename(target, backupPath)
	}
	if err := os.Rename(staged, target); err != nil {
		return err
	}
	return nil
}
