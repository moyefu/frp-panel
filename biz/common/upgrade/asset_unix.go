//go:build !windows

package upgrade

import "runtime"

func detectAssetName(binaryType string) (string, error) {
	// Linux uname -m reports "mips" on both big-endian mips and little-endian mipsle routers.
	switch runtime.GOARCH {
	case "mips", "mipsle", "mips64", "mips64le":
		return AssetNameForPlatform(runtime.GOOS, runtime.GOARCH, binaryType)
	}
	machine := unameMachine()
	if len(machine) == 0 {
		machine = runtime.GOARCH
	}
	return AssetNameForPlatform(runtime.GOOS, machine, binaryType)
}


