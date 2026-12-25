package agent

import (
	"context"
	"crypto/tls"
	"fmt"
	"strings"
	"sync"
	"time"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/imroc/req/v3"
)

type upgradeProgressReportPayload struct {
	AgentID  string              `json:"agent_id"`
	Secret   string              `json:"secret"`
	Progress bizupgrade.Progress `json:"progress"`
}

func makeUpgradeProgressReporter(cfg conf.Config) func(bizupgrade.Progress) {
	apiURL := strings.TrimRight(cfg.Agent.APIURL, "/")
	if apiURL == "" || cfg.Agent.ID == "" || cfg.Agent.Secret == "" {
		return nil
	}
	reportURL := apiURL + "/api/v2/agent/upgrade/report"
	currentVersion := conf.GetVersion().GitVersion
	client := req.C().SetTimeout(5 * time.Second)
	client.SetTLSClientConfig(&tls.Config{
		InsecureSkipVerify: cfg.Agent.TLSInsecureSkipVerify,
		MinVersion:         tls.VersionTLS12,
	})
	var (
		mu             sync.Mutex
		lastSentAt     time.Time
		lastSentPhase  bizupgrade.Phase
	)
	return func(p bizupgrade.Progress) {
		now := time.Now()
		mu.Lock()
		isDownloadTick := p.Phase == bizupgrade.PhaseDownloading && lastSentPhase == bizupgrade.PhaseDownloading && p.Percent < 100
		if isDownloadTick && now.Sub(lastSentAt) < time.Second {
			mu.Unlock()
			return
		}
		lastSentAt = now
		lastSentPhase = p.Phase
		mu.Unlock()

		p.AgentID = cfg.Agent.ID
		if p.PreviousVersion == "" {
			p.PreviousVersion = currentVersion
		}
		payload := upgradeProgressReportPayload{
			AgentID:  cfg.Agent.ID,
			Secret:   cfg.Agent.Secret,
			Progress: p,
		}
		if _, err := client.R().SetBodyJsonMarshal(payload).Post(reportURL); err != nil {
			logger.Logger(context.Background()).WithError(err).Debug("report upgrade progress failed")
		}
	}
}

// UpgradeFrpp 收到 master 下发的升级指令后，异步执行升级并快速 ACK。
// 说明：必须快速返回 response，避免 master 端 HTTP/RPC 长时间阻塞；
//
//	真正的 stop/restart 将由 upgrader service/worker 执行（会导致连接短暂断开，属于预期）。
func UpgradeFrpp(ctx *app.Context, req *pb.UpgradeAgentRequest) (*pb.CommonResponse, error) {
	cfg := ctx.GetApp().GetConfig()
	if len(req.GetAgentIds()) != 1 || req.GetAgentIds()[0] != cfg.Agent.ID {
		return nil, fmt.Errorf("upgrade agent identity mismatch")
	}

	// 默认值处理（proto3 optional 未设置时 GetXXX 返回零值）
	backup := true
	if req.Backup != nil {
		backup = req.GetBackup()
	}
	restartService := true
	if req.RestartService != nil {
		restartService = req.GetRestartService()
	}
	useGithubProxy := true
	if req.UseGithubProxy != nil {
		useGithubProxy = req.GetUseGithubProxy()
	}

	opts := bizupgrade.Options{
		Version:        req.GetVersion(),
		DownloadURL:    req.GetDownloadUrl(),
		GithubProxy:    req.GetGithubProxy(),
		UseGithubProxy: useGithubProxy,
		HTTPProxy:      req.GetHttpProxy(),
		TargetPath:     req.GetTargetPath(),
		Backup:         backup,
		ServiceName:    req.GetServiceName(),
		RestartService: restartService,
		WorkDir:        req.GetWorkdir(),
		ServiceArgs:    req.GetServiceArgs(),
		OnProgress:     makeUpgradeProgressReporter(cfg),
	}
	if req.ServiceName == nil {
		opts.ServiceName = defs.AgentServiceName
	}

	// 异步执行：确保能快速回 ACK，避免远程触发链路因重启/断连卡死
	go func() {
		bg := context.Background()
		if _, err := bizupgrade.StartWithResult(bg, opts); err != nil {
			logger.Logger(bg).WithError(err).Error("upgrade frpp failed")
		}
	}()

	return &pb.CommonResponse{
		Status: &pb.Status{
			Code:    pb.RespCode_RESP_CODE_SUCCESS,
			Message: "accepted",
		},
	}, nil
}
