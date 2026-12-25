package upgrade

// Phase 表示远程升级所处的阶段。
type Phase string

const (
	PhaseDispatched  Phase = "dispatched"
	PhaseStarting    Phase = "starting"
	PhaseDownloading Phase = "downloading"
	PhaseStaging     Phase = "staging"
	PhaseVerifying   Phase = "verifying"
	PhaseReplacing   Phase = "replacing"
	PhaseRestarting  Phase = "restarting"
	PhaseSucceeded   Phase = "succeeded"
	PhaseFailed      Phase = "failed"
)

// Progress 记录单个节点的远程升级状态与下载进度。
type Progress struct {
	AgentID          string `json:"agent_id"`
	Phase            Phase  `json:"phase"`
	PreviousVersion  string `json:"previous_version,omitempty"`
	TargetVersion    string `json:"target_version,omitempty"`
	CurrentVersion   string `json:"current_version,omitempty"`
	DownloadURL      string `json:"download_url,omitempty"`
	DownloadedBytes  int64  `json:"downloaded_bytes,omitempty"`
	TotalBytes       int64  `json:"total_bytes,omitempty"`
	SpeedBytesPerSec int64  `json:"speed_bytes_per_sec,omitempty"`
	Percent          int    `json:"percent"`
	Message          string `json:"message,omitempty"`
	Error            string `json:"error,omitempty"`
	StartedAtMs      int64  `json:"started_at_ms,omitempty"`
	UpdatedAtMs      int64  `json:"updated_at_ms,omitempty"`
	FinishedAtMs     int64  `json:"finished_at_ms,omitempty"`
}

// IsActive 返回升级是否仍在进行中（非终态）。
func (p Progress) IsActive() bool {
	switch p.Phase {
	case PhaseDispatched, PhaseStarting, PhaseDownloading, PhaseStaging, PhaseVerifying, PhaseReplacing, PhaseRestarting:
		return true
	default:
		return false
	}
}
