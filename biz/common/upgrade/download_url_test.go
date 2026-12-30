package upgrade

import (
	"fmt"
	"testing"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/stretchr/testify/require"
)

func TestAssetNameAndBuildReleaseDownloadURL(t *testing.T) {
	name, err := AssetNameForPlatform("linux", "amd64", conf.BinaryTypeFull)
	require.NoError(t, err)
	require.Equal(t, "frp-panel-linux-amd64", name)

	name, err = AssetNameForPlatform("linux", "amd64", conf.BinaryTypeAgent)
	require.NoError(t, err)
	require.Equal(t, "frp-panel-agent-linux-amd64", name)

	name, err = AssetNameForPlatform("windows", "amd64", conf.BinaryTypeAgent)
	require.NoError(t, err)
	require.Equal(t, "frp-panel-agent-windows-amd64.exe", name)

	name, err = AssetNameForPlatform("darwin", "arm64", conf.BinaryTypeFull)
	require.NoError(t, err)
	require.Equal(t, "frp-panel-darwin-arm64", name)

	name, err = AssetNameForPlatform("linux", "riscv64", conf.BinaryTypeAgent)
	require.NoError(t, err)
	require.Equal(t, "frp-panel-agent-linux-riscv64", name)

	for _, tc := range []struct {
		arch string
		want string
	}{
		{"amd64", "frp-panel-agent-lite-linux-amd64"},
		{"arm64", "frp-panel-agent-lite-linux-arm64"},
		{"armv7l", "frp-panel-agent-lite-linux-armv7l"},
		{"mips", "frp-panel-agent-lite-linux-mips"},
		{"mipsle", "frp-panel-agent-lite-linux-mipsle"},
		{"riscv64", "frp-panel-agent-lite-linux-riscv64"},
	} {
		got, err := AssetNameForPlatform("linux", tc.arch, conf.BinaryTypeAgentLite)
		require.NoError(t, err)
		require.Equal(t, tc.want, got)
	}

	_, err = AssetNameForPlatform("windows", "amd64", conf.BinaryTypeAgentLite)
	require.Error(t, err)
	_, err = AssetNameForPlatform("darwin", "arm64", conf.BinaryTypeAgentLite)
	require.Error(t, err)

	for _, tc := range []struct {
		arch string
		want string
	}{
		{"mips", "frp-panel-agent-linux-mips"},
		{"mipsle", "frp-panel-agent-linux-mipsle"},
		{"mipsel", "frp-panel-agent-linux-mipsle"},
		{"mips64", "frp-panel-agent-linux-mips64"},
		{"mips64le", "frp-panel-agent-linux-mips64le"},
		{"mips64el", "frp-panel-agent-linux-mips64le"},
	} {
		got, err := AssetNameForPlatform("linux", tc.arch, conf.BinaryTypeAgent)
		require.NoError(t, err)
		require.Equal(t, tc.want, got)

		_, err = AssetNameForPlatform("linux", tc.arch, conf.BinaryTypeFull)
		require.Error(t, err)
	}

	_, err = AssetNameForPlatform("freebsd", "amd64", conf.BinaryTypeAgent)
	require.Error(t, err)

	url, err := BuildReleaseDownloadURL("v0.2.5", "windows", "amd64", conf.BinaryTypeAgent, true, "https://githubdown.moyefu.cn/")
	require.NoError(t, err)
	require.Equal(t, "https://githubdown.moyefu.cn/https://github.com/moyefu/frp-panel/releases/download/v0.2.5/frp-panel-agent-windows-amd64.exe", url)
}

func TestBuildDownloadURL(t *testing.T) {
	prevType := conf.GetBinaryType()
	t.Cleanup(func() { conf.SetBinaryType(prevType) })
	conf.SetBinaryType(conf.BinaryTypeFull)

	asset, err := detectAssetName(conf.BinaryTypeFull)
	require.NoError(t, err)
	agentAsset, err := detectAssetName(conf.BinaryTypeAgent)
	require.NoError(t, err)

	t.Run("explicit download url wins", func(t *testing.T) {
		got, err := buildDownloadURL(Options{
			DownloadURL:    "  https://example.com/custom-frpp  ",
			Version:        "v0.2.0",
			UseGithubProxy: true,
			GithubProxy:    "https://githubdown.moyefu.cn/",
			BinaryType:     conf.BinaryTypeAgent,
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

	t.Run("auto mode respects compiled agent binary type", func(t *testing.T) {
		conf.SetBinaryType(conf.BinaryTypeAgent)
		got, err := buildDownloadURL(Options{
			Version:        "v0.2.5",
			UseGithubProxy: false,
		})
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("https://github.com/moyefu/frp-panel/releases/download/v0.2.5/%s", agentAsset), got)
	})

	t.Run("explicit full overrides compiled agent binary type", func(t *testing.T) {
		conf.SetBinaryType(conf.BinaryTypeAgent)
		got, err := buildDownloadURL(Options{
			Version:        "v0.2.5",
			UseGithubProxy: false,
			BinaryType:     conf.BinaryTypeFull,
		})
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("https://github.com/moyefu/frp-panel/releases/download/v0.2.5/%s", asset), got)
	})

	t.Run("auto mode preserves compiled agent-lite binary type", func(t *testing.T) {
		conf.SetBinaryType(conf.BinaryTypeAgentLite)
		got, err := buildDownloadURL(Options{
			Version:        "v0.2.5",
			UseGithubProxy: false,
		})
		liteAsset, liteErr := detectAssetName(conf.BinaryTypeAgentLite)
		if liteErr != nil {
			require.Error(t, err)
			return
		}
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("https://github.com/moyefu/frp-panel/releases/download/v0.2.5/%s", liteAsset), got)
	})
}
