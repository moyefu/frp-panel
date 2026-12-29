package upgrade

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultActiveStaleTimeout 是未收到进度更新时，进行中升级自动转为超时失败的阈值。
	DefaultActiveStaleTimeout = 10 * time.Minute
	// DefaultTerminalRetention 是终态（成功/失败/超时）在内存中保留展示的时间。
	DefaultTerminalRetention = 30 * time.Minute
)

var semverRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$`)

type parsedSemver struct {
	major      int
	minor      int
	patch      int
	prerelease string
}

func parseSemver(raw string) (parsedSemver, bool) {
	match := semverRe.FindStringSubmatch(strings.TrimSpace(raw))
	if match == nil {
		return parsedSemver{}, false
	}
	major, err1 := strconv.Atoi(match[1])
	minor, err2 := strconv.Atoi(match[2])
	patch, err3 := strconv.Atoi(match[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return parsedSemver{}, false
	}
	return parsedSemver{
		major:      major,
		minor:      minor,
		patch:      patch,
		prerelease: match[4],
	}, true
}

func semverAtLeast(current, target string) bool {
	pc, okC := parseSemver(current)
	pt, okT := parseSemver(target)
	if !okC || !okT {
		return false
	}
	if pc.major != pt.major {
		return pc.major > pt.major
	}
	if pc.minor != pt.minor {
		return pc.minor > pt.minor
	}
	if pc.patch != pt.patch {
		return pc.patch > pt.patch
	}
	if pc.prerelease == pt.prerelease {
		return true
	}
	if pc.prerelease == "" {
		return true
	}
	if pt.prerelease == "" {
		return false
	}
	return pc.prerelease > pt.prerelease
}

// Tracker 在内存中保存每个节点最近一次远程升级、组件安装的状态、下载进度与运行环境。
type Tracker struct {
	mu                 sync.RWMutex
	entries            map[string]Progress
	installs           map[string]map[InstallComponent]InstallProgress
	runtimeEnvs        map[string]RuntimeEnv
	now                func() time.Time
	activeStaleTimeout time.Duration
	terminalRetention  time.Duration
}

// NewTracker 创建一个新的升级状态跟踪器。
func NewTracker() *Tracker {
	return &Tracker{
		entries:            make(map[string]Progress),
		installs:           make(map[string]map[InstallComponent]InstallProgress),
		runtimeEnvs:        make(map[string]RuntimeEnv),
		now:                time.Now,
		activeStaleTimeout: DefaultActiveStaleTimeout,
		terminalRetention:  DefaultTerminalRetention,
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

// OnAgentReconnected 在节点重连注册时自动收敛正在重启或版本已变更/达标的升级状态。
func (t *Tracker) OnAgentReconnected(agentID, programVersion string) {
	if agentID == "" {
		return
	}
	now := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	entry, ok := t.entries[agentID]
	if !ok {
		return
	}
	versionSatisfied := programVersion != "" && entry.TargetVersion != "" && semverAtLeast(programVersion, entry.TargetVersion)
	if entry.Phase == PhaseFailed {
		if versionSatisfied {
			delete(t.entries, agentID)
		}
		return
	}
	if !entry.IsActive() {
		return
	}
	versionChanged := programVersion != "" && entry.PreviousVersion != "" && programVersion != entry.PreviousVersion
	if entry.Phase != PhaseRestarting && !versionChanged && !versionSatisfied {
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

func (t *Tracker) reconcileLocked(agentID, currentVersion string, nowMs int64) (Progress, bool) {
	entry, ok := t.entries[agentID]
	if !ok {
		return Progress{}, false
	}
	if entry.Phase != PhaseSucceeded && currentVersion != "" && entry.TargetVersion != "" && semverAtLeast(currentVersion, entry.TargetVersion) {
		delete(t.entries, agentID)
		return Progress{}, false
	}
	if entry.IsActive() {
		lastActivity := entry.UpdatedAtMs
		if lastActivity == 0 {
			lastActivity = entry.StartedAtMs
		}
		timeoutMs := t.activeStaleTimeout.Milliseconds()
		if timeoutMs > 0 && lastActivity > 0 && nowMs-lastActivity >= timeoutMs {
			entry.Phase = PhaseFailed
			entry.SpeedBytesPerSec = 0
			entry.Error = "upgrade timed out without progress update"
			entry.FinishedAtMs = lastActivity + timeoutMs
			entry.UpdatedAtMs = entry.FinishedAtMs
			t.entries[agentID] = entry
		}
	}
	if !entry.IsActive() {
		finishedAt := entry.FinishedAtMs
		if finishedAt == 0 {
			finishedAt = entry.UpdatedAtMs
		}
		if finishedAt == 0 {
			finishedAt = entry.StartedAtMs
		}
		retentionMs := t.terminalRetention.Milliseconds()
		if retentionMs > 0 && finishedAt > 0 && nowMs-finishedAt >= retentionMs {
			delete(t.entries, agentID)
			return Progress{}, false
		}
	}
	return entry, true
}

// Get 查询单个节点最近一次升级进度，并执行超时收敛与过期清理。
func (t *Tracker) Get(agentID string) (Progress, bool) {
	nowMs := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.reconcileLocked(agentID, "", nowMs)
}

// GetMany 批量查询多个节点最近一次升级进度，并执行超时收敛与过期清理。
func (t *Tracker) GetMany(agentIDs []string) map[string]Progress {
	return t.GetManyWithVersions(agentIDs, nil)
}

// GetManyWithVersions 批量查询多个节点的升级进度，并在当前版本已达标时自动清除旧的未成功状态。
func (t *Tracker) GetManyWithVersions(agentIDs []string, currentVersions map[string]string) map[string]Progress {
	nowMs := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make(map[string]Progress, len(agentIDs))
	for _, id := range agentIDs {
		if p, ok := t.reconcileLocked(id, currentVersions[id], nowMs); ok {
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

// MarkWorkerdInstalled 在远程安装 workerd 成功后立即更新缓存中的安装状态。
func (t *Tracker) MarkWorkerdInstalled(agentID, workerdPath string) {
	if agentID == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	env, ok := t.runtimeEnvs[agentID]
	if !ok {
		return
	}
	installed := true
	env.HasWorkerd = &installed
	if workerdPath != "" {
		env.WorkerdPath = workerdPath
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

func (t *Tracker) ensureInstallMapLocked(agentID string) map[InstallComponent]InstallProgress {
	if t.installs == nil {
		t.installs = make(map[string]map[InstallComponent]InstallProgress)
	}
	byComp := t.installs[agentID]
	if byComp == nil {
		byComp = make(map[InstallComponent]InstallProgress)
		t.installs[agentID] = byComp
	}
	return byComp
}

// RecordInstallDispatched 在 Master 下发组件安装请求前记录初始状态。
func (t *Tracker) RecordInstallDispatched(agentID string, component InstallComponent, downloadURL string) {
	if agentID == "" || !IsValidInstallComponent(component) {
		return
	}
	now := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	byComp := t.ensureInstallMapLocked(agentID)
	byComp[component] = InstallProgress{
		AgentID:     agentID,
		Component:   component,
		Phase:       InstallPhaseDispatched,
		DownloadURL: downloadURL,
		Percent:     0,
		StartedAtMs: now,
		UpdatedAtMs: now,
	}
}

// RecordInstallReport 记录 Agent 主动上报的组件安装阶段与下载进度。
func (t *Tracker) RecordInstallReport(agentID string, report InstallProgress) {
	if agentID == "" || !IsValidInstallComponent(report.Component) {
		return
	}
	now := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	byComp := t.ensureInstallMapLocked(agentID)
	existing := byComp[report.Component]
	report.AgentID = agentID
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
	if report.Phase == InstallPhaseSucceeded || report.Phase == InstallPhaseFailed {
		if report.FinishedAtMs == 0 {
			report.FinishedAtMs = now
		}
		if report.Phase == InstallPhaseSucceeded {
			report.Percent = 100
			report.SpeedBytesPerSec = 0
			report.Error = ""
		} else {
			report.SpeedBytesPerSec = 0
		}
	}
	byComp[report.Component] = report
}

// RecordInstallResult 在 Master 收到安装 RPC 最终结果后收敛状态（兼容老版本 Agent）。
func (t *Tracker) RecordInstallResult(agentID string, component InstallComponent, executablePath string, err error) {
	if agentID == "" || !IsValidInstallComponent(component) {
		return
	}
	now := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	byComp := t.ensureInstallMapLocked(agentID)
	entry := byComp[component]
	entry.AgentID = agentID
	entry.Component = component
	if entry.StartedAtMs == 0 {
		entry.StartedAtMs = now
	}
	entry.SpeedBytesPerSec = 0
	entry.UpdatedAtMs = now
	entry.FinishedAtMs = now
	if err != nil {
		entry.Phase = InstallPhaseFailed
		entry.Error = err.Error()
	} else {
		entry.Phase = InstallPhaseSucceeded
		entry.Percent = 100
		entry.Error = ""
		if executablePath != "" {
			entry.ExecutablePath = executablePath
		}
	}
	byComp[component] = entry
}

func (t *Tracker) reconcileInstallLocked(agentID string, component InstallComponent, nowMs int64) (InstallProgress, bool) {
	byComp := t.installs[agentID]
	if byComp == nil {
		return InstallProgress{}, false
	}
	entry, ok := byComp[component]
	if !ok {
		return InstallProgress{}, false
	}
	if entry.IsActive() {
		lastActivity := entry.UpdatedAtMs
		if lastActivity == 0 {
			lastActivity = entry.StartedAtMs
		}
		timeoutMs := t.activeStaleTimeout.Milliseconds()
		if timeoutMs > 0 && lastActivity > 0 && nowMs-lastActivity >= timeoutMs {
			entry.Phase = InstallPhaseFailed
			entry.SpeedBytesPerSec = 0
			entry.Error = "install timed out without progress update"
			entry.FinishedAtMs = lastActivity + timeoutMs
			entry.UpdatedAtMs = entry.FinishedAtMs
			byComp[component] = entry
		}
	}
	if !entry.IsActive() {
		finishedAt := entry.FinishedAtMs
		if finishedAt == 0 {
			finishedAt = entry.UpdatedAtMs
		}
		if finishedAt == 0 {
			finishedAt = entry.StartedAtMs
		}
		retentionMs := t.terminalRetention.Milliseconds()
		if retentionMs > 0 && finishedAt > 0 && nowMs-finishedAt >= retentionMs {
			delete(byComp, component)
			if len(byComp) == 0 {
				delete(t.installs, agentID)
			}
			return InstallProgress{}, false
		}
	}
	return entry, true
}

// GetInstall 查询单个节点指定组件的最近一次安装进度。
func (t *Tracker) GetInstall(agentID string, component InstallComponent) (InstallProgress, bool) {
	nowMs := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.reconcileInstallLocked(agentID, component, nowMs)
}

// GetManyInstalls 批量查询多个节点的组件安装进度，并执行超时收敛与过期清理。
func (t *Tracker) GetManyInstalls(agentIDs []string) map[string]map[InstallComponent]InstallProgress {
	nowMs := t.now().UnixMilli()
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make(map[string]map[InstallComponent]InstallProgress)
	for _, id := range agentIDs {
		byComp := t.installs[id]
		if byComp == nil {
			continue
		}
		comps := make([]InstallComponent, 0, len(byComp))
		for c := range byComp {
			comps = append(comps, c)
		}
		for _, c := range comps {
			if p, ok := t.reconcileInstallLocked(id, c, nowMs); ok {
				if out[id] == nil {
					out[id] = make(map[InstallComponent]InstallProgress)
				}
				out[id][c] = p
			}
		}
	}
	return out
}
