package workerd

import (
	"compress/gzip"
	"context"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/stretchr/testify/require"
)

func TestResolveWorkerdDownloadURL(t *testing.T) {
	urls := workerdDownloadURLs{
		LinuxArm64:   "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-linux-arm64.gz",
		LinuxX8664:   "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-linux-64.gz",
		WindowsX8664: "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-windows-64.gz",
		DarwinArm64:  "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-darwin-arm64.gz",
		DarwinX8664:  "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-darwin-64.gz",
	}

	t.Run("custom URL is used verbatim even when proxy is enabled", func(t *testing.T) {
		custom := "https://githubdown.moyefu.cn/https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-linux-64.gz"
		got, err := resolveWorkerdDownloadURL("  "+custom+"  ", "linux", "amd64", urls, true, "https://gh-proxy.com/")
		require.NoError(t, err)
		require.Equal(t, custom, got)
	})

	t.Run("custom URL allowed on windows arm64", func(t *testing.T) {
		custom := "https://mirror.example.com/workerd-windows-arm64.gz"
		got, err := resolveWorkerdDownloadURL(custom, "windows", "arm64", urls, true, "https://githubdown.moyefu.cn/")
		require.NoError(t, err)
		require.Equal(t, custom, got)
	})

	t.Run("default linux amd64 URL with trailing-slash proxy has single slash", func(t *testing.T) {
		got, err := resolveWorkerdDownloadURL("", "linux", "amd64", urls, true, "https://githubdown.moyefu.cn/")
		require.NoError(t, err)
		require.Equal(t, "https://githubdown.moyefu.cn/"+urls.LinuxX8664, got)
	})

	t.Run("default linux arm64 URL with proxy enabled", func(t *testing.T) {
		got, err := resolveWorkerdDownloadURL("", "linux", "arm64", urls, true, "https://githubdown.moyefu.cn")
		require.NoError(t, err)
		require.Equal(t, "https://githubdown.moyefu.cn/"+urls.LinuxArm64, got)
	})

	t.Run("default windows amd64 URL with and without proxy", func(t *testing.T) {
		got, err := resolveWorkerdDownloadURL("", "windows", "amd64", urls, true, "https://githubdown.moyefu.cn/")
		require.NoError(t, err)
		require.Equal(t, "https://githubdown.moyefu.cn/"+urls.WindowsX8664, got)

		got, err = resolveWorkerdDownloadURL("", "windows", "amd64", urls, false, "https://githubdown.moyefu.cn/")
		require.NoError(t, err)
		require.Equal(t, urls.WindowsX8664, got)
	})

	t.Run("default darwin amd64 and arm64 URLs", func(t *testing.T) {
		got, err := resolveWorkerdDownloadURL("", "darwin", "amd64", urls, false, "")
		require.NoError(t, err)
		require.Equal(t, urls.DarwinX8664, got)

		got, err = resolveWorkerdDownloadURL("", "darwin", "arm64", urls, true, "https://githubdown.moyefu.cn/")
		require.NoError(t, err)
		require.Equal(t, "https://githubdown.moyefu.cn/"+urls.DarwinArm64, got)
	})

	t.Run("default URL with empty proxy", func(t *testing.T) {
		got, err := resolveWorkerdDownloadURL("", "linux", "amd64", urls, true, "   ")
		require.NoError(t, err)
		require.Equal(t, urls.LinuxX8664, got)
	})

	t.Run("unsupported os returns error", func(t *testing.T) {
		_, err := resolveWorkerdDownloadURL("", "freebsd", "amd64", urls, false, "")
		require.Error(t, err)
		require.Contains(t, err.Error(), "unsupported os")
	})

	t.Run("unsupported arch returns error when custom URL is empty", func(t *testing.T) {
		_, err := resolveWorkerdDownloadURL("", "linux", "riscv64", urls, false, "")
		require.Error(t, err)
		require.Contains(t, err.Error(), "unsupported arch")

		_, err = resolveWorkerdDownloadURL("", "windows", "arm64", urls, false, "")
		require.Error(t, err)
		require.Contains(t, err.Error(), "unsupported arch")
	})
}

func minimalBinaryPayload(goos, goarch string) []byte {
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
		return []byte("fake-workerd-binary-content")
	}
}

func TestInstallWorkerdExtractsPlatformBinary(t *testing.T) {
	payload := minimalBinaryPayload(runtime.GOOS, runtime.GOARCH)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gz := gzip.NewWriter(w)
		_, _ = gz.Write(payload)
		_ = gz.Close()
	}))
	defer srv.Close()

	appInst := app.NewApp()
	appInst.SetConfig(conf.Config{})
	mgr := NewWorkersManager()
	installDir := t.TempDir()

	finalPath, err := mgr.InstallWorkerd(app.NewContext(context.Background(), appInst), srv.URL+"/workerd.gz", installDir)
	require.NoError(t, err)

	expectedName := "workerd"
	if runtime.GOOS == "windows" {
		expectedName = "workerd.exe"
	}
	require.Equal(t, filepath.Join(installDir, expectedName), finalPath)

	got, err := os.ReadFile(finalPath)
	require.NoError(t, err)
	require.Equal(t, payload, got)
}

func TestInstallWorkerdRejectsWrongArchBinary(t *testing.T) {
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
	expectedName := "workerd"
	if runtime.GOOS == "windows" {
		expectedName = "workerd.exe"
	}

	for _, tc := range []struct {
		name    string
		payload []byte
	}{
		{name: "wrong arch", payload: minimalBinaryPayload(runtime.GOOS, oppositeArch)},
		{name: "not executable", payload: []byte("plain text not a binary")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gz := gzip.NewWriter(w)
				_, _ = gz.Write(tc.payload)
				_ = gz.Close()
			}))
			defer srv.Close()

			appInst := app.NewApp()
			appInst.SetConfig(conf.Config{})
			mgr := NewWorkersManager()
			installDir := t.TempDir()

			_, err := mgr.InstallWorkerd(app.NewContext(context.Background(), appInst), srv.URL+"/workerd.gz", installDir)
			require.Error(t, err)
			require.Contains(t, err.Error(), "mismatch")
			_, statErr := os.Stat(filepath.Join(installDir, expectedName))
			require.True(t, os.IsNotExist(statErr))
		})
	}
}
