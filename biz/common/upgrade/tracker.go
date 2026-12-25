package upgrade

import (
	"sync"
	"time"
)

// Tracker 在内存中保存每个节点最近一次远程升级的状态、下载进度与运行环境。
type Tracker struct {
	mu          sync.RWMutex
	entries     map[string]Progress
	runtimeEnvs map[string]RuntimeEnv
	now         func() time.Time
}

// NewTracker 创建一个新的升级状态跟踪器。
func NewTracker() *Tracker {
	return &Tracker{
		entries:     make(map[string]Progress),
		runtimeEnvs: make(map[string]RuntimeEnv),
		now:         time.Now,
	}
}

var defaultTracker = NewTracker()

// DefaultTracker 返回全局共享的升级状态跟踪器（避免跨包循环依赖）。
func DefaultTracker() *Tracker {
	return defaultTracker
}

// RecordDispatched 在 Master 成功下发升级指令后记录初始状态。
func (t *Tracker) RecordDispatched(agentID, previousVersion, targetVersion, downloadURL string) {
	if agentID == "" {
		return
	}
	now := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.entries[agentID] = Progress{
		AgentID:         agentID,
		Phase:           PhaseDispatched,
		PreviousVersion: previousVersion,
		TargetVersion:   targetVersion,
		DownloadURL:     downloadURL,
		Percent:         0,
		StartedAtMs:     now,
		UpdatedAtMs:     now,
	}
}

// RecordReport 记录 Agent 主动上报的升级阶段和下载进度。
func (t *Tracker) RecordReport(agentID string, report Progress) {
	if agentID == "" {
		return
	}
	now := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	existing := t.entries[agentID]
	report.AgentID = agentID
	if report.PreviousVersion == "" {
		report.PreviousVersion = existing.PreviousVersion
	}
	if report.TargetVersion == "" {
		report.TargetVersion = existing.TargetVersion
	}
	if report.DownloadURL == "" {
		report.DownloadURL = existing.DownloadURL
	}
	if report.StartedAtMs == 0 {
		if existing.StartedAtMs != 0 {
			report.StartedAtMs = existing.StartedAtMs
		} else {
			report.StartedAtMs = now
		}
	}
	if report.UpdatedAtMs == 0 {
		report.UpdatedAtMs = now
	}
	if report.Phase == PhaseSucceeded || report.Phase == PhaseFailed {
		if report.FinishedAtMs == 0 {
			report.FinishedAtMs = now
		}
		if report.Phase == PhaseSucceeded {
			report.Percent = 100
			report.Error = ""
		}
	}
	t.entries[agentID] = report
}

// OnAgentReconnected 在节点重连注册时自动收敛正在重启或版本已变更的升级状态。
func (t *Tracker) OnAgentReconnected(agentID, programVersion string) {
	if agentID == "" {
		return
	}
	now := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	entry, ok := t.entries[agentID]
	if !ok || !entry.IsActive() {
		return
	}
	versionChanged := programVersion != "" && entry.PreviousVersion != "" && programVersion != entry.PreviousVersion
	if entry.Phase != PhaseRestarting && !versionChanged {
		return
	}
	entry.Phase = PhaseSucceeded
	entry.CurrentVersion = programVersion
	entry.Percent = 100
	entry.SpeedBytesPerSec = 0
	entry.Error = ""
	entry.UpdatedAtMs = now
	entry.FinishedAtMs = now
	t.entries[agentID] = entry
}

// Get 查询单个节点最近一次升级进度。
func (t *Tracker) Get(agentID string) (Progress, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	p, ok := t.entries[agentID]
	return p, ok
}

// GetMany 批量查询多个节点最近一次升级进度。
func (t *Tracker) GetMany(agentIDs []string) map[string]Progress {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make(map[string]Progress, len(agentIDs))
	for _, id := range agentIDs {
		if p, ok := t.entries[id]; ok {
			out[id] = p
		}
	}
	return out
}

// RecordRuntimeEnv 记录节点上报的运行环境信息。
func (t *Tracker) RecordRuntimeEnv(agentID string, env RuntimeEnv) {
	if agentID == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.runtimeEnvs == nil {
		t.runtimeEnvs = make(map[string]RuntimeEnv)
	}
	t.runtimeEnvs[agentID] = env
}

// GetRuntimeEnv 查询单个节点的运行环境信息。
func (t *Tracker) GetRuntimeEnv(agentID string) (RuntimeEnv, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	env, ok := t.runtimeEnvs[agentID]
	return env, ok
}

// GetManyRuntimeEnvs 批量查询多个节点的运行环境信息。
func (t *Tracker) GetManyRuntimeEnvs(agentIDs []string) map[string]RuntimeEnv {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make(map[string]RuntimeEnv, len(agentIDs))
	for _, id := range agentIDs {
		if env, ok := t.runtimeEnvs[id]; ok {
			out[id] = env
		}
	}
	return out
}
