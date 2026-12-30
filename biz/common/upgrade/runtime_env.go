package upgrade

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/VaalaCat/frp-panel/conf"
)

// RuntimeEnv 描述节点当前运行的操作系统、容器环境与系统服务管理器能力。
type RuntimeEnv struct {
	OS                string `json:"os"`
	Arch              string `json:"arch"`
	BinaryType        string `json:"binary_type,omitempty"`
	OSName            string `json:"os_name,omitempty"`
	OSVersion         string `json:"os_version,omitempty"`
	OSPretty          string `json:"os_pretty,omitempty"`
	IsContainer       bool   `json:"is_container"`
	ContainerRuntime  string `json:"container_runtime,omitempty"`
	HasServiceManager bool   `json:"has_service_manager"`
	ServiceManager    string `json:"service_manager,omitempty"`
	HasWireGuard      *bool  `json:"has_wireguard,omitempty"`
	WireGuardPath     string `json:"wireguard_path,omitempty"`
	HasWorkerd        *bool  `json:"has_workerd,omitempty"`
	WorkerdPath       string `json:"workerd_path,omitempty"`
	ExecutablePath    string `json:"executable_path,omitempty"`
	PID               int    `json:"pid,omitempty"`
	ManagedByService  bool   `json:"managed_by_service,omitempty"`
	LaunchMode        string `json:"launch_mode,omitempty"`
}

func isExecutableFile(goos, p string) bool {
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return false
	}
	if goos != "windows" && info.Mode()&0111 == 0 {
		return false
	}
	return true
}

func findWorkerdBinary(goos, configuredPath, cwd, exePath string) string {
	if trimmed := strings.TrimSpace(configuredPath); trimmed != "" {
		if isExecutableFile(goos, trimmed) {
			return trimmed
		}
		if goos == "windows" && isExecutableFile(goos, trimmed+".exe") {
			return trimmed + ".exe"
		}
	}

	binName := "workerd"
	if goos == "windows" {
		binName = "workerd.exe"
	}

	var dirs []string
	if strings.TrimSpace(cwd) != "" {
		dirs = append(dirs, cwd)
	}
	if strings.TrimSpace(exePath) != "" {
		dirs = append(dirs, filepath.Dir(exePath))
	}
	if goos == "windows" {
		dirs = append(dirs, `D:\Program Files\frpp`, `C:\Program Files\frpp`)
	} else {
		dirs = append(dirs, "/usr/local/bin", "/usr/bin", "/")
	}

	for _, dir := range dirs {
		cand := filepath.Join(dir, binName)
		if isExecutableFile(goos, cand) {
			return cand
		}
	}

	if lp, err := exec.LookPath(binName); err == nil && isExecutableFile(goos, lp) {
		return lp
	}
	return ""
}

// FindWorkerdBinary 探测当前节点是否已安装 workerd 可执行文件。
func FindWorkerdBinary() string {
	cwd, _ := os.Getwd()
	exePath, _ := os.Executable()
	return findWorkerdBinary(runtime.GOOS, os.Getenv("AGENT_WORKER_WORKERD_BINARY_PATH"), cwd, exePath)
}

// DetectRuntimeEnv 探测当前进程的运行环境（操作系统、版本、容器、服务管理器、可执行路径）。
func DetectRuntimeEnv() RuntimeEnv {
	env := RuntimeEnv{
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		BinaryType: conf.GetBinaryType(),
		PID:        os.Getpid(),
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		resolved := exe
		if rp, err := filepath.EvalSymlinks(exe); err == nil && rp != "" {
			resolved = rp
		}
		if abs, err := filepath.Abs(resolved); err == nil && abs != "" {
			resolved = abs
		}
		env.ExecutablePath = resolved
	}
	if conf.GetBinaryType() != conf.BinaryTypeAgentLite {
		workerdPath := FindWorkerdBinary()
		hasWorkerd := workerdPath != ""
		env.HasWorkerd = &hasWorkerd
		env.WorkerdPath = workerdPath
	}
	detectPlatformRuntimeEnv(&env)
	return env
}

// filterContainerRelevantMountInfo 仅保留 mountinfo 中挂载点为根文件系统或常见容器注入文件的行，
// 避免宿主机本身运行 Docker/containerd 时因 /var/lib/docker/... 等子挂载导致误判。
func filterContainerRelevantMountInfo(mountinfo string) string {
	var b strings.Builder
	for _, line := range strings.Split(mountinfo, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		switch fields[4] {
		case "/", "/etc/hosts", "/etc/resolv.conf", "/etc/hostname":
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// detectContainerFromProbes 根据常见的容器标记文件、环境变量与 cgroup/mountinfo 判断是否处于容器内。
func detectContainerFromProbes(
	hasDockerEnv bool,
	hasPodmanEnv bool,
	k8sHost string,
	containerEnv string,
	cgroupContent string,
	mountinfoContent string,
) (bool, string) {
	if hasDockerEnv {
		return true, "docker"
	}
	if hasPodmanEnv {
		return true, "podman"
	}
	if strings.TrimSpace(k8sHost) != "" {
		return true, "kubernetes"
	}
	if c := strings.ToLower(strings.TrimSpace(containerEnv)); c != "" {
		return true, c
	}
	combined := strings.ToLower(cgroupContent + "\n" + filterContainerRelevantMountInfo(mountinfoContent))
	switch {
	case strings.Contains(combined, "kubepods"), strings.Contains(combined, "/kubelet/pods/"):
		return true, "kubernetes"
	case strings.Contains(combined, "docker"):
		return true, "docker"
	case strings.Contains(combined, "containerd"):
		return true, "docker"
	case strings.Contains(combined, "podman"):
		return true, "podman"
	case strings.Contains(combined, "lxc"):
		return true, "container"
	default:
		return false, ""
	}
}

type linuxServiceManagerProbes struct {
	IsContainer      bool
	PID1Name         string
	HasSystemdRunDir bool
	HasSystemctl     bool
	HasRCService     bool
	HasOpenRCRunDir  bool
	HasOpenRCRunBin  bool
	HasProcdBin      bool
	HasInitctl       bool
	HasEtcInit       bool
	HasInitD         bool
	HasServiceBin    bool
	HasRCDir         bool
	HasFrppInitD     bool
	HasRunit         bool
	HasS6            bool
}

func extractPID1Name(comm, cmdline string) string {
	if c := strings.TrimSpace(comm); c != "" {
		return c
	}
	first := strings.SplitN(cmdline, "\x00", 2)[0]
	first = strings.TrimSpace(first)
	if idx := strings.LastIndexByte(first, '/'); idx >= 0 {
		first = first[idx+1:]
	}
	return strings.TrimSpace(first)
}

func isRealInitPID1(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "systemd", "init", "sysvinit", "procd", "openrc-init", "runit", "runit-init", "runsvdir", "s6-svscan":
		return true
	default:
		return false
	}
}

func pidFileMatches(content string, pid int) bool {
	if pid <= 0 {
		return false
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(content))
	return err == nil && parsed == pid
}

func detectLinuxManagedByService(isContainer bool, pid, ppid int, invocationID, rcSvcName, selfCgroup, ppidComm string, pidFileMatched bool) bool {
	if pidFileMatched {
		return true
	}
	if strings.TrimSpace(invocationID) != "" || strings.TrimSpace(rcSvcName) != "" {
		return true
	}
	if strings.Contains(selfCgroup, ".service") || strings.Contains(selfCgroup, "/services/frpp-") {
		return true
	}
	if !isContainer && ppid > 0 && pid != 1 {
		switch strings.ToLower(strings.TrimSpace(ppidComm)) {
		case "runsv", "s6-supervise", "supervisord":
			return true
		}
	}
	return false
}

func detectLinuxLaunchMode(isContainer bool, pid int, managedByService bool) string {
	if managedByService {
		return "service"
	}
	if isContainer && pid == 1 {
		return "container"
	}
	return "direct"
}

func detectLinuxServiceManagerFromProbes(p linuxServiceManagerProbes) (bool, string) {
	realInit := isRealInitPID1(p.PID1Name)
	if p.HasSystemdRunDir && p.HasSystemctl {
		return true, "systemd"
	}
	if (p.HasRCService || p.HasOpenRCRunBin) && (p.HasOpenRCRunDir || !p.IsContainer || realInit) {
		return true, "openrc"
	}
	if strings.EqualFold(strings.TrimSpace(p.PID1Name), "procd") || (p.HasProcdBin && p.HasInitD && !p.IsContainer) {
		return true, "procd"
	}
	if p.HasInitctl && p.HasEtcInit && (!p.IsContainer || realInit) {
		return true, "upstart"
	}
	if p.HasInitD && (p.HasServiceBin || p.HasRCDir || p.HasFrppInitD) && (!p.IsContainer || realInit) {
		return true, "sysvinit"
	}
	if p.HasRunit && (!p.IsContainer || realInit) {
		return true, "runit"
	}
	if p.HasS6 && (!p.IsContainer || realInit) {
		return true, "s6"
	}
	return false, ""
}

var linuxDistroDisplayNames = map[string]string{
	"ubuntu":      "Ubuntu",
	"kali":        "Kali",
	"debian":      "Debian",
	"centos":      "CentOS",
	"rocky":       "Rocky",
	"almalinux":   "AlmaLinux",
	"rhel":        "RHEL",
	"fedora":      "Fedora",
	"alpine":      "Alpine",
	"arch":        "Arch",
	"manjaro":     "Manjaro",
	"openwrt":     "OpenWrt",
	"istoreos":    "iStoreOS",
	"immortalwrt": "ImmortalWrt",
	"lede":        "LEDE",
	"armbian":     "Armbian",
	"synology":    "Synology DSM",
	"nixos":       "NixOS",
	"anolis":      "Anolis",
	"opencloudos": "OpenCloudOS",
	"openeuler":   "openEuler",
	"deepin":      "Deepin",
	"uos":         "UOS",
}

func parseOSRelease(content string) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key != "" {
			out[key] = val
		}
	}
	return out
}

func joinOSPretty(name, version string) string {
	name = strings.TrimSpace(name)
	version = strings.TrimSpace(version)
	if name == "" {
		return version
	}
	if version == "" {
		return name
	}
	return name + " " + version
}

func formatLinuxOS(osReleaseContent, fallbackPlatform, fallbackVersion string) (name, version, pretty string) {
	fields := parseOSRelease(osReleaseContent)
	id := strings.ToLower(strings.TrimSpace(fields["ID"]))
	if id == "" {
		id = strings.ToLower(strings.TrimSpace(fallbackPlatform))
	}

	switch {
	case strings.HasPrefix(id, "opensuse"):
		name = "openSUSE"
	case linuxDistroDisplayNames[id] != "":
		name = linuxDistroDisplayNames[id]
	case strings.TrimSpace(fields["NAME"]) != "":
		clean := strings.TrimSpace(fields["NAME"])
		clean = strings.TrimSpace(strings.TrimSuffix(clean, "GNU/Linux"))
		clean = strings.TrimSpace(strings.TrimSuffix(clean, "Linux"))
		if clean != "" {
			name = clean
		} else {
			name = strings.TrimSpace(fields["NAME"])
		}
	case strings.TrimSpace(fallbackPlatform) != "":
		name = strings.TrimSpace(fallbackPlatform)
	default:
		name = "Linux"
	}

	version = strings.TrimSpace(fields["VERSION_ID"])
	if version == "" {
		version = strings.TrimSpace(fallbackVersion)
	}
	return name, version, joinOSPretty(name, version)
}

var (
	winProductRe      = regexp.MustCompile(`(?i)\bWindows\s+(?:Server\s+\d{4}(?:\s+R2)?|11|10|8\.1|8|7|Vista|XP)\b`)
	winEditionSuffix  = regexp.MustCompile(`(?i)\s+\b(?:Pro|Professional|Home|Enterprise|Education|Standard|Datacenter|Ultimate|Workstation|Workstations|Evaluation|LTSC|LTSB|China|Single\s+Language|Core|for\s+Workstations|N|KN|S|IoT|Embedded)\b.*$`)
	winBuildTripletRe = regexp.MustCompile(`\b\d+\.\d+\.(\d+)\b`)
	winBuildNamedRe   = regexp.MustCompile(`(?i)\bbuild\s*(\d+)\b`)
	winPlainBuildRe   = regexp.MustCompile(`^\d{4,6}$`)
	winReleaseTokenRe = regexp.MustCompile(`(?i)\b(\d{2}H[12]|SP\d+)\b`)
	winServicePackRe  = regexp.MustCompile(`(?i)\bservice\s+pack\s+(\d+)\b`)
	winLegacyRelIDRe  = regexp.MustCompile(`\b(1507|1511|1607|1703|1709|1803|1809|1903|1909|2004)\b`)
)

func extractWindowsBuild(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if m := winBuildTripletRe.FindStringSubmatch(trimmed); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	if m := winBuildNamedRe.FindStringSubmatch(trimmed); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	if winPlainBuildRe.MatchString(trimmed) {
		if n, err := strconv.Atoi(trimmed); err == nil {
			return n
		}
	}
	return 0
}

func formatWindowsOS(platform, platformVersion string) (name, version, pretty string) {
	rawName := strings.TrimSpace(platform)
	rawName = strings.TrimSpace(strings.TrimPrefix(rawName, "Microsoft "))
	if m := winProductRe.FindString(rawName); m != "" {
		// Normalize whitespace and casing for matched Windows product names.
		name = strings.Join(strings.Fields(m), " ")
		if strings.HasPrefix(strings.ToLower(name), "windows server ") {
			name = "Windows Server " + name[len("windows server "):]
		} else if strings.HasPrefix(strings.ToLower(name), "windows ") {
			name = "Windows " + name[len("windows "):]
		}
		if strings.HasSuffix(strings.ToLower(name), " r2") {
			name = name[:len(name)-3] + " R2"
		}
	} else if rawName != "" {
		name = strings.TrimSpace(winEditionSuffix.ReplaceAllString(rawName, ""))
		if name == "" {
			name = rawName
		}
	} else {
		name = "Windows"
	}

	rawVer := strings.TrimSpace(platformVersion)
	build := extractWindowsBuild(rawVer)
	if name == "Windows 10" && build >= 22000 {
		name = "Windows 11"
	}

	if m := winReleaseTokenRe.FindStringSubmatch(rawVer); m != nil {
		version = strings.ToUpper(m[1])
	} else if m := winServicePackRe.FindStringSubmatch(rawVer); m != nil {
		version = "SP" + m[1]
	} else if m := winLegacyRelIDRe.FindStringSubmatch(rawVer); m != nil {
		version = m[1]
	}

	return name, version, joinOSPretty(name, version)
}

func formatDarwinOS(platformVersion string) (name, version, pretty string) {
	version = strings.TrimSpace(platformVersion)
	return "macOS", version, joinOSPretty("macOS", version)
}
