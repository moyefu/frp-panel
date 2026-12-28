//go:build windows

package upgrade

import "runtime"

func detectAssetName(binaryType string) (string, error) {
	return AssetNameForPlatform(runtime.GOOS, runtime.GOARCH, binaryType)
}


