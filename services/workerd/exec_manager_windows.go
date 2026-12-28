//go:build windows

package workerd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/sirupsen/logrus"
)

type workerCommand struct {
	cancel context.CancelFunc
	done   chan struct{}
}

type workerExecManager struct {
	commands utils.SyncMap[string, *workerCommand]
	// 保护 binaryPath 与 wakeCh，避免并发读写并在安装完成后立即唤醒等待中的 Worker
	binaryMu    sync.RWMutex
	binaryPath  string
	wakeCh      chan struct{}
	defaultArgs []string
}

func NewExecManager(binPath string, defaultArgs []string) app.WorkerExecManager {
	if len(defaultArgs) == 0 {
		defaultArgs = []string{"serve", "--verbose"}
	} else {
		// Filter out --watch because workerd on Windows does not support file watching:
		// "workerd serve: --watch: File watching is not yet implemented on your OS"
		filteredArgs := make([]string, 0, len(defaultArgs))
		for _, arg := range defaultArgs {
			if arg != "--watch" && arg != "-w" {
				filteredArgs = append(filteredArgs, arg)
			}
		}
		defaultArgs = filteredArgs
	}

	return &workerExecManager{
		binaryPath:  binPath,
		wakeCh:      make(chan struct{}),
		defaultArgs: defaultArgs,
	}
}

func (m *workerExecManager) resolveBinaryPathAndWake() (string, <-chan struct{}) {
	m.binaryMu.RLock()
	configured := m.binaryPath
	wake := m.wakeCh
	m.binaryMu.RUnlock()

	if configured != "" {
		if _, err := os.Stat(configured); err == nil {
			return configured, wake
		}
		if _, err := os.Stat(configured + ".exe"); err == nil {
			return configured + ".exe", wake
		}
	}

	candidates := []string{}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(cwd, "workerd.exe"),
			filepath.Join(cwd, "workerd"),
		)
	}
	if exePath, err := os.Executable(); err == nil {
		candidates = append(candidates,
			filepath.Join(filepath.Dir(exePath), "workerd.exe"),
			filepath.Join(filepath.Dir(exePath), "workerd"),
		)
	}
	candidates = append(candidates,
		`D:\Program Files\frpp\workerd.exe`,
		`C:\Program Files\frpp\workerd.exe`,
	)

	var found string
	for _, cand := range candidates {
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			found = cand
			break
		}
	}
	if found == "" {
		if lp, err := exec.LookPath("workerd.exe"); err == nil {
			found = lp
		} else if lp, err := exec.LookPath("workerd"); err == nil {
			found = lp
		}
	}
	if found != "" {
		m.binaryMu.Lock()
		if m.binaryPath == "" {
			m.binaryPath = found
		}
		wake = m.wakeCh
		m.binaryMu.Unlock()
		return found, wake
	}

	return "", wake
}

func (m *workerExecManager) RunCmd(uid string, cwd string, argv []string) {
	ctx, cancel := context.WithCancel(context.Background())
	command := &workerCommand{cancel: cancel, done: make(chan struct{})}
	if _, loaded := m.commands.LoadOrStore(uid, command); loaded {
		cancel()
		logger.Logger(ctx).Infof("command id: [%s] is already running, ignore", uid)
		return
	}

	args := slices.Concat(m.defaultArgs, argv)
	logger.Logger(ctx).Infof("start to run command, command id: [%s], argv: %s", uid, utils.MarshalForJson(argv))

	go func() {
		defer func() {
			m.commands.Delete(uid)
			close(command.done)
		}()

		logger.Logger(ctx).Infof("command id: [%s] is running!", uid)
		warnedMissing := false

		for {
			binPath, wake := m.resolveBinaryPathAndWake()
			if binPath == "" {
				if !warnedMissing {
					logger.Logger(ctx).Warnf("command id: [%s] waiting for workerd binary installation on Windows", uid)
					warnedMissing = true
				}
				select {
				case <-ctx.Done():
					logger.Logger(ctx).Infof("command id: [%s] stopped by context cancel", uid)
					return
				case <-wake:
					continue
				case <-time.After(3 * time.Second):
					continue
				}
			}
			warnedMissing = false

			cmd := exec.CommandContext(ctx, binPath, args...)
			cmd.Dir = cwd
			cmd.SysProcAttr = &syscall.SysProcAttr{
				HideWindow: true,
			}
			cmd.Stdout = logger.LoggerWriter("workerd", logrus.InfoLevel)
			cmd.Stderr = logger.LoggerWriter("workerd", logrus.ErrorLevel)
			if err := cmd.Run(); err != nil {
				if ctx.Err() != nil {
					logger.Logger(ctx).Infof("command id: [%s] stopped by context cancel", uid)
					return
				}
				logger.Logger(ctx).WithError(err).Errorf("command id: [%s] run failed, binary path: [%s], args: %s", uid, binPath, utils.MarshalForJson(args))
			}

			select {
			case <-ctx.Done():
				return
			case <-wake:
				continue
			case <-time.After(3 * time.Second):
			}
		}
	}()
}

func (m *workerExecManager) ExitCmd(uid string) {
	if command, ok := m.commands.Load(uid); ok {
		command.cancel()
		select {
		case <-command.done:
		case <-time.After(5 * time.Second):
		}
	}
}

func (m *workerExecManager) ExitAllCmd() {
	for _, uid := range m.commands.Keys() {
		m.ExitCmd(uid)
	}
}

func (m *workerExecManager) UpdateBinaryPath(path string) {
	m.binaryMu.Lock()
	m.binaryPath = path
	oldWake := m.wakeCh
	m.wakeCh = make(chan struct{})
	m.binaryMu.Unlock()
	if oldWake != nil {
		close(oldWake)
	}
}
