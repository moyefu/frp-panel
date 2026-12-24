package upgrade

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildDownloadURL(t *testing.T) {
	asset, err := detectAssetName()
	require.NoError(t, err)

	t.Run("explicit download url wins", func(t *testing.T) {
		got, err := buildDownloadURL(Options{
			DownloadURL:    "  https://example.com/custom-frpp  ",
			Version:        "v0.2.0",
			UseGithubProxy: true,
			GithubProxy:    "https://githubdown.moyefu.cn/",
		})
		require.NoError(t, err)
		require.Equal(t, "https://example.com/custom-frpp", got)
	})

	t.Run("tagged version without proxy", func(t *testing.T) {
		got, err := buildDownloadURL(Options{
			Version:        "v0.2.0",
			UseGithubProxy: false,
		})
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("https://github.com/moyefu/frp-panel/releases/download/v0.2.0/%s", asset), got)
	})

	t.Run("latest version with default proxy", func(t *testing.T) {
		got, err := buildDownloadURL(Options{
			Version:        "",
			UseGithubProxy: true,
			GithubProxy:    "https://githubdown.moyefu.cn/",
		})
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("https://githubdown.moyefu.cn/https://github.com/moyefu/frp-panel/releases/latest/download/%s", asset), got)
	})

	t.Run("proxy disabled ignores proxy url", func(t *testing.T) {
		got, err := buildDownloadURL(Options{
			Version:        "latest",
			UseGithubProxy: false,
			GithubProxy:    "https://githubdown.moyefu.cn/",
		})
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("https://github.com/moyefu/frp-panel/releases/latest/download/%s", asset), got)
	})
}
