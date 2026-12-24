package utils

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kardianos/service"
)

type fakeRestartOps struct {
	statuses    []service.Status
	statusErrs  []error
	stopErr     error
	startErrs   []error
	statusCalls int
	stopCalls   int
	startCalls  int
}

func (f *fakeRestartOps) Status() (service.Status, error) {
	idx := f.statusCalls
	f.statusCalls++
	var st service.Status = service.StatusStopped
	if len(f.statuses) > 0 {
		if idx < len(f.statuses) {
			st = f.statuses[idx]
		} else {
			st = f.statuses[len(f.statuses)-1]
		}
	}
	var err error
	if idx < len(f.statusErrs) {
		err = f.statusErrs[idx]
	}
	return st, err
}

func (f *fakeRestartOps) Stop() error {
	f.stopCalls++
	return f.stopErr
}

func (f *fakeRestartOps) Start() error {
	idx := f.startCalls
	f.startCalls++
	if idx < len(f.startErrs) {
		return f.startErrs[idx]
	}
	return nil
}

func TestExecuteSafeRestart_NormalRunning(t *testing.T) {
	ops := &fakeRestartOps{
		statuses: []service.Status{service.StatusRunning, service.StatusStopped},
	}
	err := executeSafeRestart(ops, nil, time.Second, []time.Duration{0, 0})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ops.stopCalls != 1 || ops.startCalls != 1 {
		t.Fatalf("expected 1 stop and 1 start, got stop=%d start=%d", ops.stopCalls, ops.startCalls)
	}
}

func TestExecuteSafeRestart_AlreadyStopped(t *testing.T) {
	ops := &fakeRestartOps{
		statuses: []service.Status{service.StatusStopped},
	}
	err := executeSafeRestart(ops, nil, time.Second, []time.Duration{0})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ops.stopCalls != 0 {
		t.Fatalf("expected stop to be skipped when already stopped, got %d", ops.stopCalls)
	}
	if ops.startCalls != 1 {
		t.Fatalf("expected 1 start, got %d", ops.startCalls)
	}
}

func TestExecuteSafeRestart_StopErrorWhenAlreadyStopped(t *testing.T) {
	ops := &fakeRestartOps{
		statuses: []service.Status{service.StatusRunning, service.StatusStopped, service.StatusStopped},
		stopErr:  errors.New("not active"),
	}
	err := executeSafeRestart(ops, nil, time.Second, []time.Duration{0})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ops.startCalls != 1 {
		t.Fatalf("expected start to proceed despite stop error, got startCalls=%d", ops.startCalls)
	}
}

func TestExecuteSafeRestart_StartRetriesThenSucceeds(t *testing.T) {
	ops := &fakeRestartOps{
		statuses:  []service.Status{service.StatusStopped},
		startErrs: []error{errors.New("transient 1"), errors.New("transient 2"), nil},
	}
	err := executeSafeRestart(ops, nil, time.Second, []time.Duration{0, 0, 0, 0})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ops.startCalls != 3 {
		t.Fatalf("expected 3 start attempts, got %d", ops.startCalls)
	}
}

func TestExecuteSafeRestart_StartErrorButRunning(t *testing.T) {
	ops := &fakeRestartOps{
		statuses:  []service.Status{service.StatusStopped, service.StatusRunning},
		startErrs: []error{errors.New("already running")},
	}
	err := executeSafeRestart(ops, nil, time.Second, []time.Duration{0})
	if err != nil {
		t.Fatalf("expected success when status is running, got %v", err)
	}
}

func TestExecuteSafeRestart_NotInstalled(t *testing.T) {
	ops := &fakeRestartOps{
		statuses:   []service.Status{service.StatusUnknown},
		statusErrs: []error{service.ErrNotInstalled},
	}
	err := executeSafeRestart(ops, nil, time.Second, []time.Duration{0})
	if !errors.Is(err, service.ErrNotInstalled) {
		t.Fatalf("expected ErrNotInstalled, got %v", err)
	}
	if ops.stopCalls != 0 || ops.startCalls != 0 {
		t.Fatalf("expected no stop/start calls, got stop=%d start=%d", ops.stopCalls, ops.startCalls)
	}
}

func TestExecuteSafeRestart_AllStartRetriesFail(t *testing.T) {
	ops := &fakeRestartOps{
		statuses:  []service.Status{service.StatusStopped},
		startErrs: []error{errors.New("e1"), errors.New("e2"), errors.New("e3")},
	}
	err := executeSafeRestart(ops, nil, time.Second, []time.Duration{0, 0, 0})
	if err == nil {
		t.Fatal("expected error when all start retries fail")
	}
	if !strings.Contains(err.Error(), "e3") {
		t.Fatalf("expected last error in wrapped message, got %v", err)
	}
}

func TestRestartResultFile_OKErrorTimeout(t *testing.T) {
	dir := t.TempDir()

	okPath := filepath.Join(dir, "ok.result")
	writeRestartResult(okPath, true, nil)
	if err := waitForRestartResult(context.Background(), okPath, time.Second); err != nil {
		t.Fatalf("expected nil error for ok result, got %v", err)
	}

	errPath := filepath.Join(dir, "err.result")
	writeRestartResult(errPath, false, errors.New("boom"))
	if err := waitForRestartResult(context.Background(), errPath, time.Second); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected boom error, got %v", err)
	}

	missingPath := filepath.Join(dir, "missing.result")
	if err := waitForRestartResult(context.Background(), missingPath, 250*time.Millisecond); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestOpenRestartLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "restart.log")
	f, logf := openRestartLog(path)
	if f == nil {
		t.Fatal("expected non-nil log file")
	}
	logf("hello %s", "world")
	_ = f.Close()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log file failed: %v", err)
	}
	if !strings.Contains(string(data), "hello world") {
		t.Fatalf("expected log message in file, got %q", string(data))
	}
}

func TestBuildRestartWorkerArgs(t *testing.T) {
	argv := buildRestartWorkerArgs("/usr/bin/frpp", RestartOptions{
		ServiceName:   "frpp",
		Delay:         500 * time.Millisecond,
		LogFile:       "/tmp/restart.log",
		ResultFile:    "/tmp/res.json",
		SCMHelperName: "frpp-restarter",
	})
	joined := strings.Join(argv, " ")
	for _, want := range []string{
		"/usr/bin/frpp",
		RestartWorkerSubcommand,
		"--service-name frpp",
		"--delay 500ms",
		"--log-file /tmp/restart.log",
		"--result-file /tmp/res.json",
		"--scm-helper frpp-restarter",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in argv %q", want, joined)
		}
	}
}
