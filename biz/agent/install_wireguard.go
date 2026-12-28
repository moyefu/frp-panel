package agent

import (
	"fmt"
	"net/url"
	"strings"
)

// DefaultWireGuardWindowsVersion 是未指定自定义地址时默认下载的 WireGuard for Windows MSI 版本。
const DefaultWireGuardWindowsVersion = "0.5.3"

func validateHTTPDownloadURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("download URL is empty")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid download URL: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("download URL must use http or https")
	}
	return trimmed, nil
}

func resolveWindowsWireGuardMSIURL(arch, customURL string) (string, error) {
	if trimmed := strings.TrimSpace(customURL); trimmed != "" {
		return validateHTTPDownloadURL(trimmed)
	}
	var msiArch string
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "amd64", "x86_64":
		msiArch = "amd64"
	case "arm64", "aarch64":
		msiArch = "arm64"
	case "386", "x86":
		msiArch = "x86"
	default:
		return "", fmt.Errorf("unsupported Windows architecture for WireGuard installer: %s", arch)
	}
	return fmt.Sprintf("https://download.wireguard.com/windows-client/wireguard-%s-%s.msi", msiArch, DefaultWireGuardWindowsVersion), nil
}
