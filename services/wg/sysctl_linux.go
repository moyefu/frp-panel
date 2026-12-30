//go:build linux

package wg

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const defaultProcRoot = "/proc/sys"

// 组网下一跳由AllowedIPs决定，同接口多跳转发不应发送或接受ICMP重定向。
func disableInterfaceRedirects(procRoot, iface string) error {
	for _, setting := range []string{"send_redirects", "accept_redirects"} {
		path := filepath.Join(procRoot, "net/ipv4/conf", iface, setting)
		if err := os.WriteFile(path, []byte("0"), 0o644); err != nil {
			return fmt.Errorf("disable %s for %s: %w", setting, iface, err)
		}
	}
	return nil
}

// RelayCapability 类型定义见 relay_capability.go（无 tag，全平台可见）。

// enableAndDetectRelayCapability 开启接口级 IPv4 转发并检测 IPv6 全局转发。
// IPv4 转发按入接口判定，接口级 sysctl 足够，不修改全局 net.ipv4.ip_forward；
// IPv6 是全局开关、影响宿主机路由行为，只检测不写。
func enableAndDetectRelayCapability(procRoot, iface string) RelayCapability {
	cap := RelayCapability{}

	v4path := filepath.Join(procRoot, "net/ipv4/conf", iface, "forwarding")
	if cur, err := os.ReadFile(v4path); err == nil && strings.TrimSpace(string(cur)) == "1" {
		cap.IPv4Capable = true
	} else if err := os.WriteFile(v4path, []byte("1"), 0o644); err != nil {
		cap.Reason = fmt.Sprintf("write %s: %v", v4path, err)
	} else {
		cap.IPv4Capable = true
	}

	v6path := filepath.Join(procRoot, "net/ipv6/conf/all/forwarding")
	if cur, err := os.ReadFile(v6path); err == nil && strings.TrimSpace(string(cur)) == "1" {
		cap.IPv6Capable = true
	}

	if cap.IPv4Capable && cap.Reason == "" {
		cap.Reason = detectOpenWrtFW4ZoneWarning("/sbin/fw4", "/etc/config/firewall", iface)
	}

	return cap
}

func detectOpenWrtFW4ZoneWarning(fw4BinPath, firewallConfPath, iface string) string {
	if iface == "" {
		return ""
	}
	if _, err := os.Stat(fw4BinPath); err != nil {
		return ""
	}
	data, err := os.ReadFile(firewallConfPath)
	if err != nil {
		return ""
	}
	section := ""
	hasDefaults := false
	defaultsInput := ""
	defaultsForward := ""
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "config" {
			if len(fields) >= 2 {
				section = strings.Trim(fields[1], "'\"")
				if section == "defaults" {
					hasDefaults = true
				}
			} else {
				section = ""
			}
			continue
		}
		if (fields[0] != "option" && fields[0] != "list") || len(fields) < 3 {
			continue
		}
		key := strings.Trim(fields[1], "'\"")
		if section == "defaults" {
			val := strings.ToUpper(strings.Trim(fields[2], "'\""))
			if key == "input" {
				defaultsInput = val
			} else if key == "forward" {
				defaultsForward = val
			}
			continue
		}
		if section == "zone" && (key == "device" || key == "network") {
			for _, token := range fields[2:] {
				if strings.Trim(token, "'\"") == iface {
					return ""
				}
			}
		}
	}
	if hasDefaults && defaultsInput == "ACCEPT" && defaultsForward == "ACCEPT" {
		return ""
	}
	if !hasDefaults && defaultsInput == "" && defaultsForward == "" {
		return ""
	}
	return fmt.Sprintf("openwrt fw4 detected: interface %s is not assigned to any firewall zone in /etc/config/firewall; add a zone with device '%s' so fw4 does not reject tunnel traffic", iface, iface)
}
