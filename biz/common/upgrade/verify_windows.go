//go:build windows

package upgrade

import (
	"debug/pe"
	"fmt"
	"runtime"
)

func peMachineLabel(m uint16) string {
	switch m {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		return "amd64"
	case pe.IMAGE_FILE_MACHINE_ARM64:
		return "arm64"
	case pe.IMAGE_FILE_MACHINE_I386:
		return "386"
	default:
		return fmt.Sprintf("0x%x", m)
	}
}

func verifyBinary(path string) error {
	return VerifyBinary(path)
}

// VerifyBinary 校验二进制文件是否非空且符合当前 Windows 系统的 PE 格式与 CPU 架构。
func VerifyBinary(path string) error {
	if err := verifyFileNonEmpty(path); err != nil {
		return err
	}
	f, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("binary format mismatch (not a valid Windows PE executable for %s/%s): %w", runtime.GOOS, runtime.GOARCH, err)
	}
	defer f.Close()

	switch runtime.GOARCH {
	case "amd64":
		if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
			return fmt.Errorf("binary architecture mismatch: host is %s/%s, but downloaded PE is %s", runtime.GOOS, runtime.GOARCH, peMachineLabel(f.Machine))
		}
	case "arm64":
		if f.Machine != pe.IMAGE_FILE_MACHINE_ARM64 {
			return fmt.Errorf("binary architecture mismatch: host is %s/%s, but downloaded PE is %s", runtime.GOOS, runtime.GOARCH, peMachineLabel(f.Machine))
		}
	}
	return nil
}
