package agent

import (
	"context"
	"strings"
	"sync"
	"time"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/frp-panel/utils/logger"
)

type installProgressReportPayload struct {
	AgentID  string                     `json:"agent_id"`
	Secret   string                     `json:"secret"`
	Progress bizupgrade.InstallProgress `json:"progress"`
}

func makeInstallProgressReporter(cfg conf.Config, component bizupgrade.InstallComponent) func(bizupgrade.InstallProgress) {
	apiURL := strings.TrimRight(cfg.Agent.APIURL, "/")
	if apiURL == "" || cfg.Agent.ID == "" || cfg.Agent.Secret == "" {
		return nil
	}
	reportURL := apiURL + "/api/v2/agent/install/report"
	startedAt := time.Now().UnixMilli()
	client := utils.NewHTTPClientWithTLS(5*time.Second, cfg.Agent.TLSInsecureSkipVerify)
	var (
		mu            sync.Mutex
		lastSentAt    time.Time
		lastSentPhase bizupgrade.InstallPhase
	)
	return func(p bizupgrade.InstallProgress) {
		now := time.Now()
		mu.Lock()
		isDownloadTick := p.Phase == bizupgrade.InstallPhaseDownloading &&
			lastSentPhase == bizupgrade.InstallPhaseDownloading &&
			p.Percent < 100
		if isDownloadTick && now.Sub(lastSentAt) < 500*time.Millisecond {
			mu.Unlock()
			return
		}
		lastSentAt = now
		lastSentPhase = p.Phase
		mu.Unlock()

		p.AgentID = cfg.Agent.ID
		p.Component = component
		if p.StartedAtMs == 0 {
			p.StartedAtMs = startedAt
		}
		p.UpdatedAtMs = now.UnixMilli()
		payload := installProgressReportPayload{
			AgentID:  cfg.Agent.ID,
			Secret:   cfg.Agent.Secret,
			Progress: p,
		}
		if err := utils.PostJSONWithTLS(context.Background(), client, reportURL, payload); err != nil {
			logger.Logger(context.Background()).WithError(err).Debug("report install progress failed")
		}
	}
}
