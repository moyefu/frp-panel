package workerd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"google.golang.org/protobuf/proto"
)

type workerInstance struct {
	mu          sync.Mutex
	controller  app.WorkerController
	runtimeInfo pb.WorkerRuntimeInfo
}

type workersManager struct {
	workers *utils.SyncMap[string, *workerInstance]
}

func NewWorkersManager() *workersManager {
	return &workersManager{
		workers: &utils.SyncMap[string, *workerInstance]{},
	}
}

func (m *workersManager) GetWorker(ctx *app.Context, id string) (app.WorkerController, bool) {
	instance, ok := m.workers.Load(id)
	if !ok {
		return nil, false
	}
	instance.mu.Lock()
	defer instance.mu.Unlock()
	return instance.controller, instance.controller != nil
}

func (m *workersManager) RunWorker(ctx *app.Context, id string, worker app.WorkerController) error {
	if !ctx.GetApp().GetConfig().Agent.Features.EnableFunctions {
		logger.Logger(ctx).Errorf("function features are not enabled")
		return fmt.Errorf("function features are not enabled")
	}

	if err := worker.Init(ctx); err != nil {
		return err
	}
	worker.RunWorker(ctx)

	instance, _ := m.workers.LoadOrStore(id, &workerInstance{
		runtimeInfo: pb.WorkerRuntimeInfo{WorkerId: id},
	})
	instance.mu.Lock()
	instance.controller = worker
	instance.runtimeInfo.Running = true
	instance.mu.Unlock()
	return nil
}

func (m *workersManager) StopWorker(ctx *app.Context, id string) error {
	instance, ok := m.workers.LoadAndDelete(id)
	if !ok {
		return fmt.Errorf("cannot find worker, id: %s", id)
	}
	instance.mu.Lock()
	defer instance.mu.Unlock()
	if instance.controller != nil {
		instance.controller.StopWorker(ctx)
		instance.controller.GarbageCollect()
	}
	return nil
}

func (m *workersManager) StopAllWorkers(ctx *app.Context) {
	m.workers.Range(func(_ string, instance *workerInstance) bool {
		instance.mu.Lock()
		if instance.controller != nil {
			instance.controller.StopWorker(ctx)
		}
		instance.runtimeInfo.Running = false
		instance.mu.Unlock()
		return true
	})
}

func (m *workersManager) ApplyWorker(ctx *app.Context, worker *pb.Worker) error {
	return m.applyWorker(ctx, worker, false)
}

// RedeployWorker 强制重新应用本次版本；与配置同步共用单 Worker 锁，旧命令不能覆盖新版本。
func (m *workersManager) RedeployWorker(ctx *app.Context, worker *pb.Worker) error {
	return m.applyWorker(ctx, worker, true)
}

func (m *workersManager) applyWorker(ctx *app.Context, worker *pb.Worker, redeploy bool) error {
	if worker == nil || worker.GetWorkerId() == "" || worker.GetVersion() < 1 {
		return fmt.Errorf("invalid worker config")
	}

	if !ctx.GetApp().GetConfig().Agent.Features.EnableFunctions {
		err := fmt.Errorf("function features are not enabled")
		m.RecordWorkerApplyError(ctx, worker.GetWorkerId(), worker.GetVersion(), err)
		return err
	}
	workerID := worker.GetWorkerId()
	instance, _ := m.workers.LoadOrStore(workerID, &workerInstance{
		runtimeInfo: pb.WorkerRuntimeInfo{WorkerId: workerID},
	})
	instance.mu.Lock()
	defer instance.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}

	if worker.GetVersion() < instance.runtimeInfo.AttemptedVersion {
		if redeploy {
			return fmt.Errorf("worker redeploy version is stale")
		}
		return nil
	}

	if !redeploy && worker.GetVersion() == instance.runtimeInfo.AppliedVersion && instance.controller != nil {
		instance.runtimeInfo.AttemptedVersion = worker.GetVersion()
		if m.workerRunning(ctx, workerID, instance.runtimeInfo.Running) {
			instance.runtimeInfo.Running = true
			return nil
		}
		instance.controller.RunWorker(ctx)
		instance.runtimeInfo.Running = true
		instance.runtimeInfo.ApplyError = ""
		return nil
	}

	instance.runtimeInfo.AttemptedVersion = worker.GetVersion()
	instance.runtimeInfo.ApplyError = ""
	controller := NewWorkerdController(worker, ctx.GetApp().GetConfig().Agent.Worker.WorkerdWorkDir)
	if err := controller.Init(ctx); err != nil {
		instance.runtimeInfo.ApplyError = err.Error()
		instance.runtimeInfo.Running = m.workerRunning(ctx, workerID, instance.runtimeInfo.Running)
		return err
	}

	if instance.controller != nil {
		instance.controller.StopWorker(ctx)
	}
	instance.runtimeInfo.Running = false
	controller.RunWorker(ctx)
	instance.controller = controller
	instance.runtimeInfo.AppliedVersion = worker.GetVersion()
	instance.runtimeInfo.Running = true
	return nil
}

func (m *workersManager) RecordWorkerApplyError(ctx *app.Context, workerID string, attemptedVersion int64, applyErr error) {
	instance, _ := m.workers.LoadOrStore(workerID, &workerInstance{
		runtimeInfo: pb.WorkerRuntimeInfo{WorkerId: workerID},
	})
	instance.mu.Lock()
	defer instance.mu.Unlock()
	if attemptedVersion < instance.runtimeInfo.AttemptedVersion {
		return
	}
	instance.runtimeInfo.AttemptedVersion = attemptedVersion
	instance.runtimeInfo.ApplyError = applyErr.Error()
	instance.runtimeInfo.Running = m.workerRunning(ctx, workerID, instance.runtimeInfo.Running)
}

func (m *workersManager) DeleteWorker(ctx *app.Context, workerID string) error {
	instance, ok := m.workers.LoadAndDelete(workerID)
	if !ok {
		return nil
	}
	instance.mu.Lock()
	defer instance.mu.Unlock()
	if instance.controller != nil {
		instance.controller.StopWorker(ctx)
		instance.controller.GarbageCollect()
	} else {
		NewWorkerdController(
			&pb.Worker{WorkerId: &workerID},
			ctx.GetApp().GetConfig().Agent.Worker.WorkerdWorkDir,
		).GarbageCollect()
	}
	return nil
}

func (m *workersManager) DeleteAllWorkers(ctx *app.Context) {
	for _, workerID := range m.ListWorkers() {
		_ = m.DeleteWorker(ctx, workerID)
	}
}

func (m *workersManager) ListWorkers() []string {
	workers := m.workers.ToMap()
	workerIDs := make([]string, 0, len(workers))
	for workerID := range workers {
		workerIDs = append(workerIDs, workerID)
	}
	sort.Strings(workerIDs)
	return workerIDs
}

func (m *workersManager) GetWorkerRuntime(ctx *app.Context, workerID string) (*pb.WorkerRuntimeInfo, bool) {
	instance, ok := m.workers.Load(workerID)
	if !ok {
		return nil, false
	}
	instance.mu.Lock()
	defer instance.mu.Unlock()
	instance.runtimeInfo.Running = m.workerRunning(ctx, workerID, instance.runtimeInfo.Running)
	return proto.Clone(&instance.runtimeInfo).(*pb.WorkerRuntimeInfo), true
}

func (m *workersManager) workerRunning(ctx *app.Context, workerID string, fallback bool) bool {
	status, err := m.GetWorkerStatus(ctx, workerID)
	if err != nil {
		return fallback
	}
	return status == defs.WorkerStatus_Running
}

func (m *workersManager) GetWorkerStatus(ctx *app.Context, id string) (defs.WorkerStatus, error) {
	ok, err := utils.ProcessExistsBySelf(id)
	if err != nil {
		return defs.WorkerStatus_Unknown, err
	}
	if ok {
		return defs.WorkerStatus_Running, nil
	}
	return defs.WorkerStatus_Inactive, nil
}

type workerdDownloadURLs struct {
	LinuxArm64   string
	LinuxX8664   string
	WindowsX8664 string
	DarwinArm64  string
	DarwinX8664  string
}

func resolveWorkerdDownloadURL(customURL, goos, arch string, urls workerdDownloadURLs, useProxy bool, githubProxyURL string) (string, error) {
	switch goos {
	case "linux", "windows", "darwin":
	default:
		return "", fmt.Errorf("unsupported os: %s", goos)
	}
	if trimmed := strings.TrimSpace(customURL); trimmed != "" {
		return trimmed, nil
	}
	var downloadUrl string
	switch goos + "/" + arch {
	case "linux/amd64":
		downloadUrl = urls.LinuxX8664
	case "linux/arm64":
		downloadUrl = urls.LinuxArm64
	case "windows/amd64":
		downloadUrl = urls.WindowsX8664
	case "darwin/amd64":
		downloadUrl = urls.DarwinX8664
	case "darwin/arm64":
		downloadUrl = urls.DarwinArm64
	default:
		return "", fmt.Errorf("unsupported arch: %s/%s", goos, arch)
	}
	if strings.TrimSpace(downloadUrl) == "" {
		return "", fmt.Errorf("missing default workerd download url for %s/%s", goos, arch)
	}
	if useProxy {
		if proxy := strings.TrimRight(strings.TrimSpace(githubProxyURL), "/"); proxy != "" {
			downloadUrl = proxy + "/" + strings.TrimLeft(downloadUrl, "/")
		}
	}
	return downloadUrl, nil
}

func (m *workersManager) InstallWorkerd(ctx *app.Context, url string, installDir string) (string, error) {
	arch := runtime.GOARCH
	goos := runtime.GOOS

	workerDownloadCfg := ctx.GetApp().GetConfig().Agent.Worker.WorkerdDownloadURL
	downloadUrl, err := resolveWorkerdDownloadURL(
		url,
		goos,
		arch,
		workerdDownloadURLs{
			LinuxArm64:   workerDownloadCfg.LinuxArm64,
			LinuxX8664:   workerDownloadCfg.LinuxX8664,
			WindowsX8664: workerDownloadCfg.WindowsX8664,
			DarwinArm64:  workerDownloadCfg.DarwinArm64,
			DarwinX8664:  workerDownloadCfg.DarwinX8664,
		},
		workerDownloadCfg.UseProxy,
		ctx.GetApp().GetConfig().App.GithubProxyUrl,
	)
	if err != nil {
		return "", err
	}

	proxyUrl := ctx.GetApp().GetConfig().HTTP_PROXY

	upgrade.ReportInstallProgress(ctx, upgrade.InstallProgress{
		Component:   upgrade.ComponentWorkerd,
		Phase:       upgrade.InstallPhaseStarting,
		DownloadURL: downloadUrl,
	})

	path, err := utils.DownloadFileWithProgress(
		ctx,
		downloadUrl,
		proxyUrl,
		upgrade.NewDownloadProgressEmitter(ctx, upgrade.ComponentWorkerd, downloadUrl),
	)
	if err != nil {
		logger.Logger(ctx).WithError(err).Errorf("failed to download workerd, url: %s", downloadUrl)
		return "", err
	}
	defer os.Remove(path)

	if len(installDir) == 0 {
		if goos == "windows" {
			if exePath, err := os.Executable(); err == nil && exePath != "" {
				installDir = filepath.Dir(exePath)
			} else {
				installDir = "."
			}
		} else {
			installDir = "/usr/local/bin"
		}
	}

	binName := "workerd"
	if goos == "windows" {
		binName = "workerd.exe"
	}

	upgrade.ReportInstallProgress(ctx, upgrade.InstallProgress{
		Component:   upgrade.ComponentWorkerd,
		Phase:       upgrade.InstallPhaseExtracting,
		DownloadURL: downloadUrl,
		Percent:     90,
	})
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		logger.Logger(ctx).WithError(err).Errorf("failed to create workerd install dir: %s", installDir)
		return "", err
	}
	stageDir, err := os.MkdirTemp(installDir, ".workerd-stage-*")
	if err != nil {
		logger.Logger(ctx).WithError(err).Errorf("failed to create workerd staging dir in %s", installDir)
		return "", err
	}
	defer os.RemoveAll(stageDir)

	stagedPath, err := utils.ExtractGZTo(path, binName, stageDir)
	if err != nil {
		logger.Logger(ctx).WithError(err).Errorf("failed to extract workerd, path: %s", path)
		return "", err
	}
	if err := upgrade.VerifyBinary(stagedPath); err != nil {
		logger.Logger(ctx).WithError(err).Errorf("downloaded workerd failed verification, url: %s", downloadUrl)
		return "", fmt.Errorf("workerd binary verification failed: %w", err)
	}
	finalPath := filepath.Join(installDir, binName)
	if err := os.Rename(stagedPath, finalPath); err != nil {
		if rmErr := os.Remove(finalPath); rmErr != nil && !os.IsNotExist(rmErr) {
			return "", fmt.Errorf("replace workerd binary failed: %w", err)
		}
		if retryErr := os.Rename(stagedPath, finalPath); retryErr != nil {
			return "", fmt.Errorf("replace workerd binary failed: %w", retryErr)
		}
	}

	logger.Logger(ctx).Infof("workerd installed successfully, path: %s", finalPath)

	return finalPath, nil
}
