//go:build windows

package utils

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/kardianos/service"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func preflightCheckWindows(svcName string) error {
	mHandle, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return fmt.Errorf("permission denied: Administrator privileges required to restart service %q", svcName)
		}
		return fmt.Errorf("open service control manager failed: %w", err)
	}
	m := &mgr.Mgr{Handle: mHandle}
	defer m.Disconnect()

	namePtr, err := syscall.UTF16PtrFromString(svcName)
	if err != nil {
		return fmt.Errorf("invalid service name %q: %w", svcName, err)
	}
	sHandle, err := windows.OpenService(
		m.Handle,
		namePtr,
		windows.SERVICE_QUERY_STATUS|windows.SERVICE_START|windows.SERVICE_STOP,
	)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return fmt.Errorf("service %q is not installed", svcName)
		}
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return fmt.Errorf("permission denied: Administrator privileges required to restart service %q", svcName)
		}
		return fmt.Errorf("open service %q failed: %w", svcName, err)
	}
	_ = windows.CloseServiceHandle(sHandle)
	return nil
}

type windowsRestartOps struct {
	name string
}

func (w *windowsRestartOps) openService(access uint32) (*mgr.Mgr, *mgr.Service, error) {
	mHandle, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, nil, err
	}
	m := &mgr.Mgr{Handle: mHandle}

	namePtr, err := syscall.UTF16PtrFromString(w.name)
	if err != nil {
		_ = m.Disconnect()
		return nil, nil, err
	}
	sHandle, err := windows.OpenService(m.Handle, namePtr, access)
	if err != nil {
		_ = m.Disconnect()
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil, nil, service.ErrNotInstalled
		}
		return nil, nil, err
	}
	return m, &mgr.Service{Handle: sHandle, Name: w.name}, nil
}

func (w *windowsRestartOps) Status() (service.Status, error) {
	m, s, err := w.openService(windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return service.StatusUnknown, err
	}
	defer m.Disconnect()
	defer s.Close()

	st, err := s.Query()
	if err != nil {
		return service.StatusUnknown, err
	}
	switch st.State {
	case svc.Running, svc.StartPending:
		return service.StatusRunning, nil
	case svc.Stopped:
		return service.StatusStopped, nil
	default:
		return service.StatusUnknown, nil
	}
}

func (w *windowsRestartOps) Stop() error {
	m, s, err := w.openService(windows.SERVICE_QUERY_STATUS | windows.SERVICE_STOP)
	if err != nil {
		return err
	}
	defer m.Disconnect()
	defer s.Close()

	st, err := s.Query()
	if err != nil {
		return err
	}
	if st.State == svc.Stopped || st.State == svc.StopPending {
		return nil
	}
	_, err = s.Control(svc.Stop)
	if errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return nil
	}
	return err
}

func (w *windowsRestartOps) Start() error {
	m, s, err := w.openService(windows.SERVICE_QUERY_STATUS | windows.SERVICE_START)
	if err != nil {
		return err
	}
	defer m.Disconnect()
	defer s.Close()

	err = s.Start()
	if errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return nil
	}
	return err
}

func restartSystemService(ctx context.Context, opts RestartOptions) (RestartResult, error) {
	if err := preflightCheckWindows(opts.ServiceName); err != nil {
		return RestartResult{}, err
	}

	if opts.Wait {
		opts.ResultFile = newTempResultFilePath(opts.ServiceName)
		defer os.Remove(opts.ResultFile)
	}

	exePath, err := resolveExecutablePath(opts.ExePath)
	if err != nil {
		return RestartResult{}, err
	}

	method, err := spawnDetachedWindowsWorker(exePath, opts)
	if err != nil {
		return RestartResult{}, fmt.Errorf("spawn detached restart worker failed: %w", err)
	}

	if opts.Wait {
		err := waitForRestartResult(ctx, opts.ResultFile, opts.WaitTimeout)
		return RestartResult{
			Dispatched: false,
			Method:     method,
			LogFile:    opts.LogFile,
		}, err
	}

	return RestartResult{
		Dispatched: true,
		Method:     method,
		LogFile:    opts.LogFile,
	}, nil
}

func spawnDetachedWindowsWorker(exePath string, opts RestartOptions) (string, error) {
	startWinProc := func(flags uint32) error {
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
				CreationFlags: flags,
			},
		}
		p, err := os.StartProcess(exePath, argv, attr)
		if err != nil {
			return err
		}
		_ = p.Release()
		return nil
	}

	// Attempt 1: detached + new process group + break away from Job Object.
	breakawayFlags := uint32(windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_BREAKAWAY_FROM_JOB)
	if err := startWinProc(breakawayFlags); err == nil {
		return "detached-worker", nil
	}

	// Attempt 2: Job Object denied breakaway; fallback to temporary oneshot Windows SCM service (Session 0).
	if err := spawnViaWindowsSCMHelper(exePath, opts); err == nil {
		return "windows-scm-helper", nil
	}

	// Attempt 3: detached + new process group without breakaway flag.
	fallbackFlags := uint32(windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP)
	if err := startWinProc(fallbackFlags); err != nil {
		return "", err
	}
	return "detached-worker", nil
}

func spawnViaWindowsSCMHelper(exePath string, opts RestartOptions) error {
	helperName := opts.ServiceName + "-restarter"
	helperOpts := opts
	helperOpts.SCMHelperName = helperName

	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()

	// Clean up any stale helper service best-effort before creating a fresh one.
	if existing, openErr := m.OpenService(helperName); openErr == nil {
		_, _ = existing.Control(svc.Stop)
		_ = existing.Delete()
		_ = existing.Close()
		time.Sleep(300 * time.Millisecond)
	}

	args := buildRestartWorkerArgs(exePath, helperOpts)[1:]
	s, err := m.CreateService(helperName, exePath, mgr.Config{
		DisplayName: helperName,
		Description: "Temporary frp-panel restart helper",
		StartType:   mgr.StartManual,
	}, args...)
	if err != nil {
		return err
	}
	defer s.Close()

	if err := s.Start(); err != nil {
		_ = s.Delete()
		return err
	}
	return nil
}

func deleteWindowsService(name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()

	s, err := m.OpenService(name)
	if err != nil {
		return err
	}
	defer s.Close()

	return s.Delete()
}

type windowsSCMHelperHandler struct {
	opts RestartOptions
}

func (h *windowsSCMHelperHandler) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown
	changes <- svc.Status{State: svc.StartPending}
	changes <- svc.Status{State: svc.Running, Accepts: accepted}

	done := make(chan error, 1)
	go func() {
		done <- runWindowsRestartBody(h.opts)
	}()

	var workerErr error
	for {
		select {
		case workerErr = <-done:
			changes <- svc.Status{State: svc.StopPending}
			_ = deleteWindowsService(h.opts.SCMHelperName)
			if workerErr != nil {
				return true, 1
			}
			return false, 0
		case req := <-r:
			switch req.Cmd {
			case svc.Interrogate:
				changes <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				// Ignore premature stop requests while completing the restart so we never strand the target stopped.
				changes <- svc.Status{State: svc.Running, Accepts: accepted}
			}
		}
	}
}

func runRestartWorker(_ context.Context, opts RestartOptions) error {
	isWinSvc, _ := svc.IsWindowsService()
	if isWinSvc && len(opts.SCMHelperName) > 0 {
		return svc.Run(opts.SCMHelperName, &windowsSCMHelperHandler{opts: opts})
	}
	return runWindowsRestartBody(opts)
}

func runWindowsRestartBody(opts RestartOptions) error {
	logFile, logf := openRestartLog(opts.LogFile)
	if logFile != nil {
		defer logFile.Close()
	}

	logf("restart worker started for service=%q delay=%s scm_helper=%q", opts.ServiceName, opts.Delay, opts.SCMHelperName)
	if opts.Delay > 0 {
		time.Sleep(opts.Delay)
	}

	ops := &windowsRestartOps{name: opts.ServiceName}
	err := executeSafeRestart(ops, logf, defaultStopTimeout, defaultStartRetryBackoffs)
	if err != nil {
		logf("restart failed: %v", err)
		writeRestartResult(opts.ResultFile, false, err)
		return err
	}

	logf("restart completed successfully")
	writeRestartResult(opts.ResultFile, true, nil)
	return nil
}
