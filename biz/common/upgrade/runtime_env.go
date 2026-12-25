package upgrade

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// RuntimeEnv 描述节点当前运行的操作系统、容器环境与系统服务管理器能力。
type RuntimeEnv struct {
	OS                string `json:"os"`
	Arch              string `json:"arch"`
	IsContainer       bool   `json:"is_container"`
	ContainerRuntime  string `json:"container_runtime,omitempty"`
	HasServiceManager bool   `json:"has_service_manager"`
	ServiceManager    string `json:"service_manager,omitempty"`
	ExecutablePath    string `json:"executable_path,omitempty"`
}

// DetectRuntimeEnv 探测当前进程的运行环境（容器、服务管理器、可执行路径）。
func DetectRuntimeEnv() RuntimeEnv {
	env := RuntimeEnv{
		OS:   runtime.GOOS,
		Arch: runtime.GOARCH,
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
	detectPlatformRuntimeEnv(&env)
	return env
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
	combined := strings.ToLower(cgroupContent + "\n" + mountinfoContent)
	switch {
	case strings.Contains(combined, "kubepods"):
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
