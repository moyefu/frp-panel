//go:build !windows

package workerd

import (
	"context"
	"os/exec"
	"slices"
	"sync"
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

// NewExecManager 配置 workerd 的可执行文件和启动参数。
func NewExecManager(binPath string, defaultArgs []string) app.WorkerExecManager {
	// 1. 配置启动命令。
	if len(defaultArgs) == 0 {
		defaultArgs = []string{"serve", "--verbose"}
	}

	return &workerExecManager{
		binaryPath:  binPath,
		wakeCh:      make(chan struct{}),
		defaultArgs: defaultArgs,
	}
}

func (m *workerExecManager) getBinaryPathAndWake() (string, <-chan struct{}) {
	m.binaryMu.RLock()
	binPath := m.binaryPath
	wake := m.wakeCh
	m.binaryMu.RUnlock()
	return binPath, wake
}

// RunCmd 启动 Worker 进程，并在进程意外退出后重启。
func (m *workerExecManager) RunCmd(uid string, cwd string, argv []string) {
	// 1. 按 Worker ID 登记本次命令。
	ctx, cancel := context.WithCancel(context.Background())
	command := &workerCommand{cancel: cancel, done: make(chan struct{})}
	if _, loaded := m.commands.LoadOrStore(uid, command); loaded {
		cancel()
		logger.Logger(ctx).Infof("command id: [%s] is already running, ignore", uid)
		return
	}

	// 2. 运行进程；停止后移除命令记录并通知等待方。
	args := slices.Concat(m.defaultArgs, argv)
	go func() {
		defer func() {
			m.commands.Delete(uid)
			close(command.done)
		}()
		logger.Logger(ctx).Infof("command id: [%s] is running!", uid)
		warnedMissing := false
		for {
			binPath, wake := m.getBinaryPathAndWake()
			if binPath == "" {
				if !warnedMissing {
					logger.Logger(ctx).Warnf("command id: [%s] waiting for workerd binary installation", uid)
					warnedMissing = true
				}
				select {
				case <-ctx.Done():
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
			cmd.Stdout = logger.LoggerWriter("workerd", logrus.InfoLevel)
			cmd.Stderr = logger.LoggerWriter("workerd", logrus.ErrorLevel)
			if err := cmd.Run(); err != nil && ctx.Err() == nil {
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

// ExitCmd 停止 Worker 并等待进程退出、命令记录清理完成。
func (m *workerExecManager) ExitCmd(uid string) {
	// 1. 取消命令并等待监督循环结束。
	if command, ok := m.commands.Load(uid); ok {
		command.cancel()
		<-command.done
	}
}

// ExitAllCmd 停止所有已登记的 Worker。
func (m *workerExecManager) ExitAllCmd() {
	// 1. 按 Worker ID 逐个停止。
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
