//go:build linux

package upgrade

import (
	"io"
	"os"
	"os/exec"
)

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

func detectPlatformRuntimeEnv(env *RuntimeEnv) {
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

	if fileExists("/run/systemd/system") {
		if _, err := exec.LookPath("systemctl"); err == nil {
			env.HasServiceManager = true
			env.ServiceManager = "systemd"
			return
		}
	}
	if _, err := exec.LookPath("rc-service"); err == nil {
		env.HasServiceManager = true
		env.ServiceManager = "openrc"
		return
	}
	env.HasServiceManager = false
	env.ServiceManager = ""
}
