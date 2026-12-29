//go:build !windows

package upgrade

import (
	"debug/elf"
	"debug/macho"
	"errors"
	"fmt"
	"runtime"
)

func elfMachineLabel(m elf.Machine) string {
	switch m {
	case elf.EM_X86_64:
		return "amd64 (x86_64)"
	case elf.EM_AARCH64:
		return "arm64 (aarch64)"
	case elf.EM_ARM:
		return "arm"
	case elf.EM_386:
		return "386"
	default:
		return m.String()
	}
}

func machoCPULabel(c macho.Cpu) string {
	switch c {
	case macho.CpuAmd64:
		return "amd64 (x86_64)"
	case macho.CpuArm64:
		return "arm64"
	case macho.Cpu386:
		return "386"
	default:
		return c.String()
	}
}

func verifyBinary(path string) error {
	return VerifyBinary(path)
}

// VerifyBinary 校验二进制文件是否非空且符合当前系统的可执行文件格式与 CPU 架构。
func VerifyBinary(path string) error {
	if err := verifyFileNonEmpty(path); err != nil {
		return err
	}

	switch runtime.GOOS {
	case "linux":
		f, err := elf.Open(path)
		if err != nil {
			return fmt.Errorf("binary format mismatch (not a valid Linux ELF executable for %s/%s): %w", runtime.GOOS, runtime.GOARCH, err)
		}
		defer f.Close()
		switch runtime.GOARCH {
		case "amd64":
			if f.FileHeader.Machine != elf.EM_X86_64 {
				return fmt.Errorf("binary architecture mismatch: host is %s/%s, but downloaded ELF is %s", runtime.GOOS, runtime.GOARCH, elfMachineLabel(f.FileHeader.Machine))
			}
		case "arm64":
			if f.FileHeader.Machine != elf.EM_AARCH64 {
				return fmt.Errorf("binary architecture mismatch: host is %s/%s, but downloaded ELF is %s", runtime.GOOS, runtime.GOARCH, elfMachineLabel(f.FileHeader.Machine))
			}
		case "arm":
			if f.FileHeader.Machine != elf.EM_ARM {
				return fmt.Errorf("binary architecture mismatch: host is %s/%s, but downloaded ELF is %s", runtime.GOOS, runtime.GOARCH, elfMachineLabel(f.FileHeader.Machine))
			}
		}
		return nil
	case "darwin":
		if fat, err := macho.OpenFat(path); err == nil {
			defer fat.Close()
			want := macho.CpuAmd64
			if runtime.GOARCH == "arm64" {
				want = macho.CpuArm64
			} else if runtime.GOARCH != "amd64" {
				return nil
			}
			for _, arch := range fat.Arches {
				if arch.Cpu == want {
					return nil
				}
			}
			return fmt.Errorf("binary architecture mismatch: host is %s/%s, but downloaded Universal Mach-O does not include %s", runtime.GOOS, runtime.GOARCH, runtime.GOARCH)
		} else if !errors.Is(err, macho.ErrNotFat) {
			return fmt.Errorf("binary format mismatch (not a valid macOS Mach-O executable for %s/%s): %w", runtime.GOOS, runtime.GOARCH, err)
		}
		f, err := macho.Open(path)
		if err != nil {
			return fmt.Errorf("binary format mismatch (not a valid macOS Mach-O executable for %s/%s): %w", runtime.GOOS, runtime.GOARCH, err)
		}
		defer f.Close()
		switch runtime.GOARCH {
		case "amd64":
			if f.Cpu != macho.CpuAmd64 {
				return fmt.Errorf("binary architecture mismatch: host is %s/%s, but downloaded Mach-O is %s", runtime.GOOS, runtime.GOARCH, machoCPULabel(f.Cpu))
			}
		case "arm64":
			if f.Cpu != macho.CpuArm64 {
				return fmt.Errorf("binary architecture mismatch: host is %s/%s, but downloaded Mach-O is %s", runtime.GOOS, runtime.GOARCH, machoCPULabel(f.Cpu))
			}
		}
		return nil
	default:
		// 其他 Unix-like：仅做非空校验
		return nil
	}
}


