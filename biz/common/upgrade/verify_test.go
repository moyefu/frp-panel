package upgrade

import (
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func minimalBinaryHeader(goos, goarch string) []byte {
	switch goos {
	case "linux":
		buf := make([]byte, 64)
		copy(buf[0:4], []byte{0x7f, 'E', 'L', 'F'})
		buf[4] = byte(elf.ELFCLASS64)
		buf[5] = byte(elf.ELFDATA2LSB)
		buf[6] = byte(elf.EV_CURRENT)
		binary.LittleEndian.PutUint16(buf[16:18], uint16(elf.ET_EXEC))
		machine := elf.EM_X86_64
		if goarch == "arm64" {
			machine = elf.EM_AARCH64
		} else if goarch == "arm" {
			machine = elf.EM_ARM
		}
		binary.LittleEndian.PutUint16(buf[18:20], uint16(machine))
		binary.LittleEndian.PutUint32(buf[20:24], uint32(elf.EV_CURRENT))
		binary.LittleEndian.PutUint16(buf[52:54], 64)
		return buf
	case "darwin":
		buf := make([]byte, 32)
		binary.LittleEndian.PutUint32(buf[0:4], macho.Magic64)
		cpu := macho.CpuAmd64
		if goarch == "arm64" {
			cpu = macho.CpuArm64
		}
		binary.LittleEndian.PutUint32(buf[4:8], uint32(cpu))
		binary.LittleEndian.PutUint32(buf[12:16], uint32(macho.TypeExec))
		return buf
	case "windows":
		buf := make([]byte, 128)
		buf[0] = 'M'
		buf[1] = 'Z'
		binary.LittleEndian.PutUint32(buf[0x3c:0x40], 0x40)
		copy(buf[0x40:0x44], []byte{'P', 'E', 0, 0})
		machine := uint16(pe.IMAGE_FILE_MACHINE_AMD64)
		if goarch == "arm64" {
			machine = pe.IMAGE_FILE_MACHINE_ARM64
		}
		binary.LittleEndian.PutUint16(buf[0x44:0x46], machine)
		return buf
	default:
		return nil
	}
}

func TestVerifyBinary(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("unsupported test OS")
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("unsupported test arch")
	}
	oppositeArch := "arm64"
	if runtime.GOARCH == "arm64" {
		oppositeArch = "amd64"
	}

	dir := t.TempDir()

	validPath := filepath.Join(dir, "valid-bin")
	require.NoError(t, os.WriteFile(validPath, minimalBinaryHeader(runtime.GOOS, runtime.GOARCH), 0o755))
	require.NoError(t, VerifyBinary(validPath))

	wrongArchPath := filepath.Join(dir, "wrong-arch-bin")
	require.NoError(t, os.WriteFile(wrongArchPath, minimalBinaryHeader(runtime.GOOS, oppositeArch), 0o755))
	err := VerifyBinary(wrongArchPath)
	require.Error(t, err)
	require.Contains(t, err.Error(), "binary architecture mismatch")

	plainPath := filepath.Join(dir, "plain.txt")
	require.NoError(t, os.WriteFile(plainPath, []byte("not an executable"), 0o755))
	err = VerifyBinary(plainPath)
	require.Error(t, err)
	require.Contains(t, err.Error(), "binary format mismatch")
}
