package workerd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolveWorkerdDownloadURL(t *testing.T) {
	const (
		defaultArm64 = "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-linux-arm64.gz"
		defaultX8664 = "https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-linux-64.gz"
	)

	t.Run("custom URL is used verbatim even when proxy is enabled", func(t *testing.T) {
		custom := "https://githubdown.moyefu.cn/https://github.com/cloudflare/workerd/releases/download/v1.20250505.0/workerd-linux-64.gz"
		got, err := resolveWorkerdDownloadURL("  "+custom+"  ", "amd64", defaultArm64, defaultX8664, true, "https://ghfast.top/")
		require.NoError(t, err)
		require.Equal(t, custom, got)
	})

	t.Run("default amd64 URL with trailing-slash proxy has single slash", func(t *testing.T) {
		got, err := resolveWorkerdDownloadURL("", "amd64", defaultArm64, defaultX8664, true, "https://githubdown.moyefu.cn/")
		require.NoError(t, err)
		require.Equal(t, "https://githubdown.moyefu.cn/"+defaultX8664, got)
	})

	t.Run("default arm64 URL with proxy enabled", func(t *testing.T) {
		got, err := resolveWorkerdDownloadURL("", "arm64", defaultArm64, defaultX8664, true, "https://githubdown.moyefu.cn")
		require.NoError(t, err)
		require.Equal(t, "https://githubdown.moyefu.cn/"+defaultArm64, got)
	})

	t.Run("default URL with proxy disabled or empty proxy", func(t *testing.T) {
		got, err := resolveWorkerdDownloadURL("", "amd64", defaultArm64, defaultX8664, false, "https://githubdown.moyefu.cn/")
		require.NoError(t, err)
		require.Equal(t, defaultX8664, got)

		got, err = resolveWorkerdDownloadURL("", "amd64", defaultArm64, defaultX8664, true, "   ")
		require.NoError(t, err)
		require.Equal(t, defaultX8664, got)
	})

	t.Run("unsupported arch returns error when custom URL is empty", func(t *testing.T) {
		_, err := resolveWorkerdDownloadURL("", "riscv64", defaultArm64, defaultX8664, false, "")
		require.Error(t, err)
		require.Contains(t, err.Error(), "unsupported arch")
	})
}
