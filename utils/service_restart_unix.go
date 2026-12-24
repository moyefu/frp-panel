//go:build !windows

package utils

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/kardianos/service"
)

func restartSystemService(ctx context.Context, opts RestartOptions) (RestartResult, error) {
	s, err := CreateSystemService(opts.ServiceName, nil, func() {})
	if err != nil {
		return RestartResult{}, err
	}

	if s.Platform() == "linux-systemd" {
		installed, err := systemServiceInstalled(s, opts.ServiceName)
		if err != nil {
			return RestartResult{}, err
		}
		if !installed {
			return RestartResult{}, fmt.Errorf("service %q is not installed", opts.ServiceName)
		}

		unitName := opts.ServiceName + ".service"
		args := []string{"--no-ask-password", "restart"}
		if !opts.Wait {
			args = append(args, "--no-block")
		}
		args = append(args, unitName)

		if opts.Wait {
			logger.Logger(ctx).Infof("restarting systemd unit [%s] (waiting for completion)...", unitName)
		} else {
			logger.Logger(ctx).Infof("dispatching atomic systemd restart for [%s]; connection may drop briefly", unitName)
		}

		out, err := exec.CommandContext(ctx, "systemctl", args...).CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if len(msg) > 0 {
				return RestartResult{}, fmt.Errorf("systemctl restart %s failed: %w: %s", unitName, err, msg)
			}
			return RestartResult{}, fmt.Errorf("systemctl restart %s failed: %w", unitName, err)
		}
		return RestartResult{
			Dispatched: !opts.Wait,
			Method:     "systemd",
		}, nil
	}

	// Non-systemd Linux (OpenRC / SysV / Upstart), macOS (launchd), BSD, etc.
	if os.Geteuid() != 0 {
		return RestartResult{}, fmt.Errorf("permission denied: root privileges required to restart service %q (please run with sudo)", opts.ServiceName)
	}
	if _, err := s.Status(); errors.Is(err, service.ErrNotInstalled) {
		return RestartResult{}, fmt.Errorf("service %q is not installed", opts.ServiceName)
	}

	if opts.Wait {
		opts.ResultFile = newTempResultFilePath(opts.ServiceName)
		defer os.Remove(opts.ResultFile)
	}

	exePath, err := resolveExecutablePath(opts.ExePath)
	if err != nil {
		return RestartResult{}, err
	}

	if err := spawnDetachedUnixWorker(exePath, opts); err != nil {
		return RestartResult{}, fmt.Errorf("spawn detached restart worker failed: %w", err)
	}

	if opts.Wait {
		err := waitForRestartResult(ctx, opts.ResultFile, opts.WaitTimeout)
		return RestartResult{
			Dispatched: false,
			Method:     "detached-worker",
			LogFile:    opts.LogFile,
		}, err
	}

	return RestartResult{
		Dispatched: true,
		Method:     "detached-worker",
		LogFile:    opts.LogFile,
	}, nil
}

func spawnDetachedUnixWorker(exePath string, opts RestartOptions) error {
	argv := buildRestartWorkerArgs(exePath, opts)
	devnull, _ := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	files := []*os.File{os.Stdin, os.Stdout, os.Stderr}
	if devnull != nil {
		files = []*os.File{devnull, devnull, devnull}
		defer devnull.Close()
	}
	attr := &os.ProcAttr{
		Dir:   filepath.Dir(exePath),
		Env:   os.Environ(),
		Files: files,
		Sys: &syscall.SysProcAttr{
			Setsid: true,
		},
	}

	p, err := os.StartProcess(exePath, argv, attr)
	if err != nil {
		return err
	}
	_ = p.Release()
	return nil
}

func runRestartWorker(_ context.Context, opts RestartOptions) error {
	signal.Ignore(syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)

	logFile, logf := openRestartLog(opts.LogFile)
	if logFile != nil {
		defer logFile.Close()
	}

	logf("restart worker started for service=%q delay=%s", opts.ServiceName, opts.Delay)
	if opts.Delay > 0 {
		time.Sleep(opts.Delay)
	}

	s, err := CreateSystemService(opts.ServiceName, nil, func() {})
	if err != nil {
		logf("create system service controller failed: %v", err)
		writeRestartResult(opts.ResultFile, false, err)
		return err
	}

	err = executeSafeRestart(s, logf, defaultStopTimeout, defaultStartRetryBackoffs)
	if err != nil {
		logf("restart failed: %v", err)
		writeRestartResult(opts.ResultFile, false, err)
		return err
	}

	logf("restart completed successfully")
	writeRestartResult(opts.ResultFile, true, nil)
	return nil
}
