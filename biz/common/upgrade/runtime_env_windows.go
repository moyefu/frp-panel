//go:build windows

package upgrade

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/kardianos/service"
	"github.com/shirou/gopsutil/v4/host"
	"golang.org/x/sys/windows/registry"
)

// FindWindowsWireGuardExe 检查是否已安装官方 WireGuard for Windows。
func FindWindowsWireGuardExe() string {
	if p, err := exec.LookPath("wireguard"); err == nil && p != "" {
		return p
	}
	def := filepath.Join(os.Getenv("ProgramFiles"), "WireGuard", "wireguard.exe")
	if _, err := os.Stat(def); err == nil {
		return def
	}
	return ""
}

func readWindowsRegistryVersion() (productName, displayInfo string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "", ""
	}
	defer k.Close()

	productName, _, _ = k.GetStringValue("ProductName")
	displayVersion, _, _ := k.GetStringValue("DisplayVersion")
	releaseID, _, _ := k.GetStringValue("ReleaseId")
	buildNumber, _, _ := k.GetStringValue("CurrentBuildNumber")
	csdVersion, _, _ := k.GetStringValue("CSDVersion")

	parts := make([]string, 0, 3)
	if v := strings.TrimSpace(displayVersion); v != "" {
		parts = append(parts, v)
	} else if v := strings.TrimSpace(releaseID); v != "" {
		parts = append(parts, v)
	}
	if v := strings.TrimSpace(csdVersion); v != "" {
		parts = append(parts, v)
	}
	if v := strings.TrimSpace(buildNumber); v != "" {
		parts = append(parts, "Build "+v)
	}
	return productName, strings.Join(parts, " ")
}

func detectPlatformRuntimeEnv(env *RuntimeEnv) {
	env.HasServiceManager = true
	env.ServiceManager = "windows-service"
	env.ManagedByService = !service.Interactive()
	if env.ManagedByService {
		env.LaunchMode = "service"
	} else {
		env.LaunchMode = "direct"
	}

	wgPath := FindWindowsWireGuardExe()
	hasWG := wgPath != ""
	env.HasWireGuard = &hasWG
	if hasWG {
		env.WireGuardPath = wgPath
	}

	productName, displayInfo := readWindowsRegistryVersion()
	if productName == "" {
		if p, _, v, err := host.PlatformInformation(); err == nil {
			productName = p
			if displayInfo == "" {
				displayInfo = v
			}
		}
	}
	env.OSName, env.OSVersion, env.OSPretty = formatWindowsOS(productName, displayInfo)
}
