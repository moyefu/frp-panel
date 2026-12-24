package utils

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kardianos/service"
)

const (
	RestartWorkerSubcommand = "__restart-worker"
	DefaultRestartDelay     = 500 * time.Millisecond
	defaultRestartWaitTime  = 60 * time.Second
	defaultStopTimeout      = 30 * time.Second
	restartStopPollInterval = 200 * time.Millisecond
	restartResultPollEvery  = 150 * time.Millisecond
)

var defaultStartRetryBackoffs = []time.Duration{
	500 * time.Millisecond,
	1 * time.Second,
	1 * time.Second,
	2 * time.Second,
	2 * time.Second,
}

type RestartOptions struct {
	ServiceName   string
	Delay         time.Duration
	Wait          bool
	WaitTimeout   time.Duration
	LogFile       string
	ResultFile    string
	SCMHelperName string
	ExePath       string
}

type RestartResult struct {
	Dispatched bool
	Method     string
	LogFile    string
}

type restartWorkerResult struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type restartOps interface {
	Status() (service.Status, error)
	Stop() error
	Start() error
}

func DefaultRestartLogFile() string {
	return filepath.Join(os.TempDir(), "frp-panel-restart.log")
}

func normalizeRestartOptions(opts RestartOptions) (RestartOptions, error) {
	opts.ServiceName = strings.TrimSpace(opts.ServiceName)
	if len(opts.ServiceName) == 0 {
		return opts, errors.New("service name is empty")
	}
	if opts.Delay < 0 {
		opts.Delay = 0
	}
	if opts.WaitTimeout <= 0 {
		opts.WaitTimeout = defaultRestartWaitTime
	}
	opts.LogFile = strings.TrimSpace(opts.LogFile)
	if len(opts.LogFile) == 0 {
		opts.LogFile = DefaultRestartLogFile()
	}
	opts.ResultFile = strings.TrimSpace(opts.ResultFile)
	opts.SCMHelperName = strings.TrimSpace(opts.SCMHelperName)
	opts.ExePath = strings.TrimSpace(opts.ExePath)
	return opts, nil
}

func resolveExecutablePath(override string) (string, error) {
	p := strings.TrimSpace(override)
	if len(p) == 0 {
		exe, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("get current executable failed: %w", err)
		}
		p = exe
	}
	p = strings.TrimSuffix(p, " (deleted)")
	if real, err := filepath.EvalSymlinks(p); err == nil && len(real) > 0 {
		p = real
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", fmt.Errorf("resolve absolute executable path failed: %w", err)
	}
	return abs, nil
}

func openRestartLog(logFile string) (*os.File, func(format string, args ...any)) {
	noop := func(string, ...any) {}
	logFile = strings.TrimSpace(logFile)
	if len(logFile) == 0 {
		logFile = DefaultRestartLogFile()
	}
	if err := os.MkdirAll(filepath.Dir(logFile), 0755); err != nil {
		return nil, noop
	}
	f, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, noop
	}
	pid := os.Getpid()
	logf := func(format string, args ...any) {
		msg := fmt.Sprintf(format, args...)
		line := fmt.Sprintf("[%s] [pid=%d] %s\n", time.Now().Format(time.RFC3339), pid, msg)
		_, _ = f.WriteString(line)
		_ = f.Sync()
	}
	return f, logf
}

func writeRestartResult(path string, ok bool, err error) {
	path = strings.TrimSpace(path)
	if len(path) == 0 {
		return
	}
	res := restartWorkerResult{OK: ok}
	if err != nil {
		res.Error = err.Error()
	}
	data, mErr := json.Marshal(res)
	if mErr != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	tmp := path + ".tmp"
	if wErr := os.WriteFile(tmp, data, 0644); wErr != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func waitForRestartResult(ctx context.Context, path string, timeout time.Duration) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if timeout <= 0 {
		timeout = defaultRestartWaitTime
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(restartResultPollEvery)
	defer ticker.Stop()

	for {
		if data, err := os.ReadFile(path); err == nil {
			var res restartWorkerResult
			if uErr := json.Unmarshal(data, &res); uErr != nil {
				return fmt.Errorf("parse restart worker result failed: %w", uErr)
			}
			if !res.OK {
				if len(res.Error) > 0 {
					return errors.New(res.Error)
				}
				return errors.New("restart worker failed")
			}
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("read restart worker result failed: %w", err)
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for restart worker canceled: %w", ctx.Err())
		case <-deadline.C:
			return fmt.Errorf("timed out after %s waiting for restart worker result", timeout)
		case <-ticker.C:
		}
	}
}

func buildRestartWorkerArgs(exePath string, opts RestartOptions) []string {
	argv := []string{
		exePath,
		RestartWorkerSubcommand,
		"--service-name", opts.ServiceName,
		"--delay", opts.Delay.String(),
		"--log-file", opts.LogFile,
	}
	if len(opts.ResultFile) > 0 {
		argv = append(argv, "--result-file", opts.ResultFile)
	}
	if len(opts.SCMHelperName) > 0 {
		argv = append(argv, "--scm-helper", opts.SCMHelperName)
	}
	return argv
}

func newTempResultFilePath(svcName string) string {
	safe := strings.NewReplacer("/", "_", "\\", "_", " ", "_", ":", "_").Replace(svcName)
	return filepath.Join(os.TempDir(), fmt.Sprintf("frp-panel-restart-%s-%d-%d.result", safe, os.Getpid(), time.Now().UnixNano()))
}

func executeSafeRestart(ops restartOps, logf func(string, ...any), stopTimeout time.Duration, retryBackoffs []time.Duration) error {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if stopTimeout <= 0 {
		stopTimeout = defaultStopTimeout
	}
	if len(retryBackoffs) == 0 {
		retryBackoffs = defaultStartRetryBackoffs
	}

	st, err := ops.Status()
	if errors.Is(err, service.ErrNotInstalled) {
		logf("service is not installed: %v", err)
		return err
	}
	if err != nil {
		logf("query initial status failed (continuing): %v", err)
	}

	if st == service.StatusStopped {
		logf("service already stopped, skipping stop step")
	} else {
		logf("stopping service (current status=%v)", st)
		if stopErr := ops.Stop(); stopErr != nil {
			afterErrStatus, stErr := ops.Status()
			if stErr == nil && afterErrStatus == service.StatusStopped {
				logf("service already stopped (stop returned: %v)", stopErr)
			} else {
				logf("warning: stop returned error (status=%v, err=%v); continuing to wait and start", afterErrStatus, stopErr)
			}
		}

		deadline := time.Now().Add(stopTimeout)
		for {
			cur, stErr := ops.Status()
			if stErr == nil && cur == service.StatusStopped {
				logf("service stopped")
				break
			}
			if time.Now().After(deadline) {
				logf("warning: timed out after %s waiting for service to stop (last status=%v, err=%v); proceeding to start", stopTimeout, cur, stErr)
				break
			}
			time.Sleep(restartStopPollInterval)
		}
	}

	var lastErr error
	for i, backoff := range retryBackoffs {
		attempt := i + 1
		logf("starting service (attempt %d/%d)", attempt, len(retryBackoffs))
		startErr := ops.Start()
		if startErr == nil {
			logf("service started successfully")
			return nil
		}
		if cur, stErr := ops.Status(); stErr == nil && cur == service.StatusRunning {
			logf("service is running (start returned: %v)", startErr)
			return nil
		}
		lastErr = startErr
		logf("start attempt %d/%d failed: %v", attempt, len(retryBackoffs), startErr)
		if i < len(retryBackoffs)-1 && backoff > 0 {
			time.Sleep(backoff)
		}
	}

	return fmt.Errorf("failed to start service after %d attempts: %w", len(retryBackoffs), lastErr)
}

func RestartSystemService(ctx context.Context, opts RestartOptions) (RestartResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opts, err := normalizeRestartOptions(opts)
	if err != nil {
		return RestartResult{}, err
	}
	return restartSystemService(ctx, opts)
}

func RunRestartWorker(ctx context.Context, opts RestartOptions) error {
	if ctx == nil {
		ctx = context.Background()
	}
	opts, err := normalizeRestartOptions(opts)
	if err != nil {
		return err
	}
	return runRestartWorker(ctx, opts)
}
