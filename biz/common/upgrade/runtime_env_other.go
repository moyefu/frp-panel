//go:build !linux

package upgrade

import (
	"os/exec"
	"runtime"
)

func detectPlatformRuntimeEnv(env *RuntimeEnv) {
	switch runtime.GOOS {
	case "darwin":
		if _, err := exec.LookPath("launchctl"); err == nil {
			env.HasServiceManager = true
			env.ServiceManager = "launchd"
		}
	case "windows":
		env.HasServiceManager = true
		env.ServiceManager = "windows-service"
	default:
		env.HasServiceManager = false
	}
}
