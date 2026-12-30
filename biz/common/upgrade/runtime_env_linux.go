//go:build linux

package upgrade

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/shirou/gopsutil/v4/host"
)

func matchesFrppServicePIDFile(pid int) bool {
	if pid <= 0 {
		return false
	}
	candidates := []string{
		"/var/run/frpp-agent-v02.pid",
		"/run/frpp-agent-v02.pid",
		"/var/run/frpp-master-v02.pid",
		"/run/frpp-master-v02.pid",
	}
	seen := make(map[string]struct{}, len(candidates))
	for _, p := range candidates {
		seen[p] = struct{}{}
		if pidFileMatches(readSmallFile(p), pid) {
			return true
		}
	}
	for _, pattern := range []string{"/var/run/frpp*.pid", "/run/frpp*.pid"} {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, p := range matches {
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			if pidFileMatches(readSmallFile(p), pid) {
				return true
			}
		}
	}
	return false
}

const maxProbeReadBytes = 32 * 1024

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func readSmallFile(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxProbeReadBytes))
	if err != nil {
		return ""
	}
	return string(data)
}

func findExecutable(name string, fallbacks ...string) string {
	if p, err := exec.LookPath(name); err == nil && p != "" {
		return p
	}
	for _, candidate := range fallbacks {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate
		}
	}
	return ""
}

func detectPlatformRuntimeEnv(env *RuntimeEnv) {
	osRelease := readSmallFile("/etc/os-release")
	if osRelease == "" {
		osRelease = readSmallFile("/usr/lib/os-release")
	}
	var fallbackPlatform, fallbackVersion string
	if osRelease == "" {
		if p, _, v, err := host.PlatformInformation(); err == nil {
			fallbackPlatform, fallbackVersion = p, v
		}
	}
	env.OSName, env.OSVersion, env.OSPretty = formatLinuxOS(osRelease, fallbackPlatform, fallbackVersion)

	cgroup := readSmallFile("/proc/1/cgroup") + "\n" + readSmallFile("/proc/self/cgroup")
	mountinfo := readSmallFile("/proc/1/mountinfo")
	if mountinfo == "" {
		mountinfo = readSmallFile("/proc/self/mountinfo")
	}
	env.IsContainer, env.ContainerRuntime = detectContainerFromProbes(
		fileExists("/.dockerenv"),
		fileExists("/run/.containerenv"),
		os.Getenv("KUBERNETES_SERVICE_HOST"),
		os.Getenv("container"),
		cgroup,
		mountinfo,
	)

	wgPath := findExecutable("wg", "/usr/bin/wg", "/usr/sbin/wg", "/sbin/wg", "/usr/local/bin/wg")
	hasWG := wgPath != ""
	env.HasWireGuard = &hasWG
	if hasWG {
		env.WireGuardPath = wgPath
	}

	probes := linuxServiceManagerProbes{
		IsContainer:      env.IsContainer,
		PID1Name:         extractPID1Name(readSmallFile("/proc/1/comm"), readSmallFile("/proc/1/cmdline")),
		HasSystemdRunDir: fileExists("/run/systemd/system"),
		HasSystemctl:     findExecutable("systemctl", "/bin/systemctl", "/usr/bin/systemctl") != "",
		HasRCService:     findExecutable("rc-service", "/sbin/rc-service", "/usr/sbin/rc-service", "/bin/rc-service", "/usr/bin/rc-service") != "",
		HasOpenRCRunDir:  fileExists("/run/openrc"),
		HasOpenRCRunBin:  fileExists("/sbin/openrc-run"),
		HasProcdBin:      fileExists("/sbin/procd"),
		HasInitctl:       findExecutable("initctl", "/sbin/initctl", "/usr/sbin/initctl") != "",
		HasEtcInit:       fileExists("/etc/init"),
		HasInitD:         fileExists("/etc/init.d"),
		HasServiceBin:    findExecutable("service", "/sbin/service", "/usr/sbin/service", "/bin/service", "/usr/bin/service") != "",
		HasRCDir:         fileExists("/etc/rc.d"),
		HasFrppInitD:     fileExists("/etc/init.d/frpp-agent-v02") || fileExists("/etc/init.d/frpp-master-v02"),
		HasRunit:         findExecutable("sv", "/usr/bin/sv", "/sbin/sv", "/bin/sv") != "" && (fileExists("/var/service") || fileExists("/run/runit")),
		HasS6:            findExecutable("s6-svc", "/usr/bin/s6-svc", "/sbin/s6-svc", "/bin/s6-svc") != "" && fileExists("/run/service"),
	}
	env.HasServiceManager, env.ServiceManager = detectLinuxServiceManagerFromProbes(probes)
	ppid := os.Getppid()
	ppidComm := ""
	if ppid > 0 {
		ppidComm = readSmallFile("/proc/" + strconv.Itoa(ppid) + "/comm")
	}
	selfCgroup := readSmallFile("/proc/self/cgroup")
	env.ManagedByService = detectLinuxManagedByService(
		env.IsContainer,
		env.PID,
		ppid,
		os.Getenv("INVOCATION_ID"),
		os.Getenv("RC_SVCNAME"),
		selfCgroup,
		ppidComm,
		matchesFrppServicePIDFile(env.PID),
	)
	env.LaunchMode = detectLinuxLaunchMode(env.IsContainer, env.PID, env.ManagedByService)
}
