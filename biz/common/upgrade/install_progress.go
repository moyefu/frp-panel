package upgrade

import (
	"context"
	"time"
)

// InstallComponent 表示可远程安装的组件类型。
type InstallComponent string

const (
	ComponentWorkerd   InstallComponent = "workerd"
	ComponentWireGuard InstallComponent = "wireguard"
)

// IsValidInstallComponent 判断组件标识是否受支持。
func IsValidInstallComponent(c InstallComponent) bool {
	return c == ComponentWorkerd || c == ComponentWireGuard
}

// InstallPhase 表示远程安装组件所处的阶段。
type InstallPhase string

const (
	InstallPhaseDispatched  InstallPhase = "dispatched"
	InstallPhaseStarting    InstallPhase = "starting"
	InstallPhaseDownloading InstallPhase = "downloading"
	InstallPhaseExtracting  InstallPhase = "extracting"
	InstallPhaseInstalling  InstallPhase = "installing"
	InstallPhaseVerifying   InstallPhase = "verifying"
	InstallPhaseSucceeded   InstallPhase = "succeeded"
	InstallPhaseFailed      InstallPhase = "failed"
)

// InstallProgress 记录单个节点某组件的远程安装状态与下载进度。
type InstallProgress struct {
	AgentID          string           `json:"agent_id"`
	Component        InstallComponent `json:"component"`
	Phase            InstallPhase     `json:"phase"`
	DownloadURL      string           `json:"download_url,omitempty"`
	DownloadedBytes  int64            `json:"downloaded_bytes,omitempty"`
	TotalBytes       int64            `json:"total_bytes,omitempty"`
	SpeedBytesPerSec int64            `json:"speed_bytes_per_sec,omitempty"`
	Percent          int              `json:"percent"`
	ExecutablePath   string           `json:"executable_path,omitempty"`
	Message          string           `json:"message,omitempty"`
	Error            string           `json:"error,omitempty"`
	StartedAtMs      int64            `json:"started_at_ms,omitempty"`
	UpdatedAtMs      int64            `json:"updated_at_ms,omitempty"`
	FinishedAtMs     int64            `json:"finished_at_ms,omitempty"`
}

// IsActive 返回安装是否仍在进行中（非终态）。
func (p InstallProgress) IsActive() bool {
	switch p.Phase {
	case InstallPhaseDispatched, InstallPhaseStarting, InstallPhaseDownloading,
		InstallPhaseExtracting, InstallPhaseInstalling, InstallPhaseVerifying:
		return true
	default:
		return false
	}
}

type installReporterKey struct{}

// WithInstallReporter 将安装进度回调函数挂载到 context 中。
func WithInstallReporter(ctx context.Context, reporter func(InstallProgress)) context.Context {
	if ctx == nil || reporter == nil {
		return ctx
	}
	return context.WithValue(ctx, installReporterKey{}, reporter)
}

// ReportInstallProgress 向 context 中挂载的 reporter 上报安装进度（未挂载则忽略）。
func ReportInstallProgress(ctx context.Context, p InstallProgress) {
	if ctx == nil {
		return
	}
	reporter, ok := ctx.Value(installReporterKey{}).(func(InstallProgress))
	if !ok || reporter == nil {
		return
	}
	reporter(p)
}

// NewDownloadProgressEmitter 创建一个带节流（约 400ms，终值必发）的下载进度回调。
func NewDownloadProgressEmitter(ctx context.Context, component InstallComponent, downloadURL string) func(downloaded, total int64) {
	downloadStart := time.Now()
	var lastEmit time.Time
	return func(downloaded, total int64) {
		now := time.Now()
		final := total > 0 && downloaded >= total
		if !final && !lastEmit.IsZero() && now.Sub(lastEmit) < 400*time.Millisecond {
			return
		}
		lastEmit = now
		percent := -1
		if total > 0 {
			percent = int((downloaded * 100) / total)
			if percent > 100 {
				percent = 100
			}
		}
		var speed int64
		if elapsed := now.Sub(downloadStart).Seconds(); elapsed > 0.1 {
			speed = int64(float64(downloaded) / elapsed)
		}
		ReportInstallProgress(ctx, InstallProgress{
			Component:        component,
			Phase:            InstallPhaseDownloading,
			DownloadURL:      downloadURL,
			DownloadedBytes:  downloaded,
			TotalBytes:       total,
			SpeedBytesPerSec: speed,
			Percent:          percent,
		})
	}
}
