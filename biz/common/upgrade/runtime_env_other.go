//go:build !linux && !windows

package upgrade

import (
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/shirou/gopsutil/v4/host"
)

func detectPlatformRuntimeEnv(env *RuntimeEnv) {
	switch runtime.GOOS {
	case "darwin":
		if _, _, v, err := host.PlatformInformation(); err == nil {
			env.OSName, env.OSVersion, env.OSPretty = formatDarwinOS(v)
		} else {
			env.OSName, env.OSVersion, env.OSPretty = formatDarwinOS("")
		}
		if _, err := exec.LookPath("launchctl"); err == nil {
			env.HasServiceManager = true
			env.ServiceManager = "launchd"
		} else if info, err := os.Stat("/bin/launchctl"); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			env.HasServiceManager = true
			env.ServiceManager = "launchd"
		}
		xpc := strings.TrimSpace(os.Getenv("XPC_SERVICE_NAME"))
		env.ManagedByService = xpc != "" && xpc != "0" && !strings.HasPrefix(xpc, "application.")
		if env.ManagedByService {
			env.LaunchMode = "service"
		} else {
			env.LaunchMode = "direct"
		}
	default:
		if p, _, v, err := host.PlatformInformation(); err == nil && p != "" {
			env.OSName = p
			env.OSVersion = v
			env.OSPretty = joinOSPretty(p, v)
		} else {
			env.OSName = runtime.GOOS
			env.OSPretty = runtime.GOOS
		}
		env.HasServiceManager = false
		env.ManagedByService = false
		env.LaunchMode = "direct"
	}
}
