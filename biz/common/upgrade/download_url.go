package upgrade

import (
	"fmt"
	"strings"

	"github.com/VaalaCat/frp-panel/conf"
)

const DefaultGithubRepo = "moyefu/frp-panel"

// NormalizeBinaryType 规范化升级包类型，返回 "agent"、"agent-lite"、"full" 或 ""（自动匹配）。
func NormalizeBinaryType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return ""
	case conf.BinaryTypeAgentLite:
		return conf.BinaryTypeAgentLite
	case conf.BinaryTypeAgent:
		return conf.BinaryTypeAgent
	case conf.BinaryTypeFull:
		return conf.BinaryTypeFull
	default:
		return ""
	}
}

// AssetNameForPlatform 返回指定系统、架构与包类型（full / agent / agent-lite）对应的 Release 资产文件名。
func AssetNameForPlatform(goos, arch, binaryType string) (string, error) {
	bt := NormalizeBinaryType(binaryType)
	osName := strings.ToLower(strings.TrimSpace(goos))
	machine := strings.ToLower(strings.TrimSpace(arch))

	prefix := "frp-panel"
	switch bt {
	case conf.BinaryTypeAgentLite:
		if osName != "linux" {
			return "", fmt.Errorf("极简版 agent-lite 仅支持 Linux 平台 (%s %s)", goos, arch)
		}
		prefix = "frp-panel-agent-lite"
	case conf.BinaryTypeAgent:
		prefix = "frp-panel-agent"
	}

	switch osName {
	case "linux":
		switch machine {
		case "x86_64", "amd64":
			return prefix + "-linux-amd64", nil
		case "aarch64", "arm64":
			return prefix + "-linux-arm64", nil
		case "armv7l":
			return prefix + "-linux-armv7l", nil
		case "armv6l":
			return prefix + "-linux-armv6l", nil
		case "riscv64":
			return prefix + "-linux-riscv64", nil
		case "mips", "mipsle", "mipsel", "mips64", "mips64le", "mips64el":
			normalized := machine
			switch normalized {
			case "mipsel":
				normalized = "mipsle"
			case "mips64el":
				normalized = "mips64le"
			}
			if bt == conf.BinaryTypeAgentLite {
				return "frp-panel-agent-lite-linux-" + normalized, nil
			}
			if bt == conf.BinaryTypeFull {
				return "", fmt.Errorf("暂不支持全量包 (%s %s)，请使用精简版 agent", goos, arch)
			}
			return "frp-panel-agent-linux-" + normalized, nil
		}
	case "darwin":
		switch machine {
		case "x86_64", "amd64":
			return prefix + "-darwin-amd64", nil
		case "arm64", "aarch64":
			return prefix + "-darwin-arm64", nil
		}
	case "windows":
		switch machine {
		case "x86_64", "amd64":
			return prefix + "-windows-amd64.exe", nil
		case "aarch64", "arm64":
			return prefix + "-windows-arm64.exe", nil
		}
	}
	return "", fmt.Errorf("暂不支持的系统/架构: %s %s", goos, arch)
}

// BuildReleaseDownloadURL 按版本、系统、架构、包类型与加速代理拼接 GitHub Release 下载地址。
func BuildReleaseDownloadURL(version, goos, arch, binaryType string, useGithubProxy bool, githubProxy string) (string, error) {
	ver := strings.TrimSpace(version)
	if len(ver) == 0 {
		ver = "latest"
	}
	asset, err := AssetNameForPlatform(goos, arch, binaryType)
	if err != nil {
		return "", err
	}
	release := fmt.Sprintf("download/%s", ver)
	if ver == "latest" {
		release = "latest/download"
	}
	url := fmt.Sprintf("https://github.com/%s/releases/%s/%s", DefaultGithubRepo, release, asset)
	if useGithubProxy && len(strings.TrimSpace(githubProxy)) > 0 {
		url = fmt.Sprintf("%s/%s", strings.TrimRight(strings.TrimSpace(githubProxy), "/"), url)
	}
	return url, nil
}

func buildDownloadURL(opt Options) (string, error) {
	if u := strings.TrimSpace(opt.DownloadURL); len(u) > 0 {
		return u, nil
	}
	binaryType := NormalizeBinaryType(opt.BinaryType)
	if binaryType == "" {
		binaryType = conf.GetBinaryType()
	}
	asset, err := detectAssetName(binaryType)
	if err != nil {
		return "", err
	}
	version := strings.TrimSpace(opt.Version)
	if len(version) == 0 {
		version = "latest"
	}
	release := fmt.Sprintf("download/%s", version)
	if version == "latest" {
		release = "latest/download"
	}
	url := fmt.Sprintf("https://github.com/%s/releases/%s/%s", DefaultGithubRepo, release, asset)
	if opt.UseGithubProxy && len(strings.TrimSpace(opt.GithubProxy)) > 0 {
		url = fmt.Sprintf("%s/%s", strings.TrimRight(strings.TrimSpace(opt.GithubProxy), "/"), url)
	}
	return url, nil
}


