//go:build !windows

package upgrade

import "runtime"

func detectAssetName(binaryType string) (string, error) {
	machine := unameMachine()
	if len(machine) == 0 {
		machine = runtime.GOARCH
	}
	return AssetNameForPlatform(runtime.GOOS, machine, binaryType)
}


