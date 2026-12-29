package agent

import (
	"context"
	"crypto/tls"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/imroc/req/v3"
)

func workerdInstallDir() (string, error) {
	if runtime.GOOS == "windows" {
		if exePath, err := os.Executable(); err == nil && exePath != "" {
			return filepath.Dir(exePath), nil
		}
	}
	return os.Getwd()
}

func reportRuntimeEnvAsync(cfg conf.Config) {
	apiURL := strings.TrimRight(cfg.Agent.APIURL, "/")
	if apiURL == "" || cfg.Agent.ID == "" || cfg.Agent.Secret == "" {
		return
	}
	go func() {
		reportCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		client := req.C().SetTimeout(5 * time.Second)
		client.SetTLSClientConfig(&tls.Config{
			InsecureSkipVerify: cfg.Agent.TLSInsecureSkipVerify,
			MinVersion:         tls.VersionTLS12,
		})
		payload := struct {
			AgentID    string                `json:"agent_id"`
			Secret     string                `json:"secret"`
			RuntimeEnv bizupgrade.RuntimeEnv `json:"runtime_env"`
		}{
			AgentID:    cfg.Agent.ID,
			Secret:     cfg.Agent.Secret,
			RuntimeEnv: bizupgrade.DetectRuntimeEnv(),
		}
		if _, err := client.R().SetContext(reportCtx).SetBodyJsonMarshal(payload).Post(apiURL + "/api/v2/agent/runtime-env"); err != nil {
			logger.Logger(context.Background()).WithError(err).Debug("report agent runtime env after workerd install failed")
		}
	}()
}

func InstallWorkerd(ctx *app.Context, req *pb.InstallAgentWorkerdRequest) (*pb.CommonResponse, error) {
	if req.GetAgentId() != ctx.GetApp().GetConfig().Agent.ID {
		return nil, fmt.Errorf("install workerd agent identity mismatch")
	}
	if !ctx.GetApp().GetConfig().Agent.Features.EnableFunctions {
		logger.Logger(ctx).Errorf("function features are not enabled")
		return nil, fmt.Errorf("function features are not enabled")
	}

	workersMgr := ctx.GetApp().GetWorkersManager()

	installDir, err := workerdInstallDir()
	if err != nil {
		return nil, fmt.Errorf("get workerd installation directory: %w", err)
	}

	reporter := makeInstallProgressReporter(ctx.GetApp().GetConfig(), bizupgrade.ComponentWorkerd)
	installCtx := app.NewContext(bizupgrade.WithInstallReporter(ctx, reporter), ctx.GetApp())

	binPath, err := workersMgr.InstallWorkerd(installCtx, req.GetDownloadUrl(), installDir)
	if err != nil {
		if reporter != nil {
			reporter(bizupgrade.InstallProgress{
				Component:    bizupgrade.ComponentWorkerd,
				Phase:        bizupgrade.InstallPhaseFailed,
				DownloadURL:  req.GetDownloadUrl(),
				Error:        err.Error(),
				FinishedAtMs: time.Now().UnixMilli(),
			})
		}
		logger.Logger(ctx).Errorf("failed to install workerd: %v", err)
		return nil, fmt.Errorf("failed to install workerd: %v", err)
	}

	if reporter != nil {
		reporter(bizupgrade.InstallProgress{
			Component:      bizupgrade.ComponentWorkerd,
			Phase:          bizupgrade.InstallPhaseVerifying,
			Percent:        95,
			ExecutablePath: binPath,
		})
	}
	if execMgr := ctx.GetApp().GetWorkerExecManager(); execMgr != nil {
		execMgr.UpdateBinaryPath(binPath)
	}
	if controller := ctx.GetApp().GetAgentController(); controller != nil {
		controller.RequestSync()
		controller.RequestReport()
	}
	reportRuntimeEnvAsync(ctx.GetApp().GetConfig())
	if reporter != nil {
		reporter(bizupgrade.InstallProgress{
			Component:      bizupgrade.ComponentWorkerd,
			Phase:          bizupgrade.InstallPhaseSucceeded,
			Percent:        100,
			ExecutablePath: binPath,
			FinishedAtMs:   time.Now().UnixMilli(),
		})
	}

	return &pb.CommonResponse{
		Status: &pb.Status{
			Code:    pb.RespCode_RESP_CODE_SUCCESS,
			Message: "ok",
		},
	}, nil
}
