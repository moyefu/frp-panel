//go:build windows

package wg

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/sirupsen/logrus"

	"github.com/VaalaCat/frp-panel/defs"
)

func newKernelPlatformOps() (kernelPlatformOps, error) {
	exe, err := findWireGuardExe()
	if err != nil {
		return nil, err
	}
	return &windowsKernelOps{exePath: exe}, nil
}

// findWireGuardExe 检测官方 WireGuard for Windows(spec §11:检测不到则报错引导)
func findWireGuardExe() (string, error) {
	if p, err := exec.LookPath("wireguard"); err == nil {
		return p, nil
	}
	def := filepath.Join(os.Getenv("ProgramFiles"), "WireGuard", "wireguard.exe")
	if _, err := os.Stat(def); err == nil {
		return def, nil
	}
	return "", errors.New("wireguard.exe not found: install the official WireGuard for Windows (https://www.wireguard.com/install/) to use the kernel backend")
}

type windowsKernelOps struct {
	exePath string
}

func (o *windowsKernelOps) confPath(ifce *defs.WireGuardConfig) string {
	return filepath.Join(os.TempDir(), "frpp-wg", ifce.GetInterfaceName()+".conf")
}

func (o *windowsKernelOps) createLink(ifce *defs.WireGuardConfig, log *logrus.Entry) error {
	conf, err := buildWindowsTunnelConf(ifce)
	if err != nil {
		return err
	}
	path := o.confPath(ifce)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		return err
	}
	// 幂等:同名服务残留时先卸载(忽略"不存在"错误)
	_ = exec.Command(o.exePath, "/uninstalltunnelservice", ifce.GetInterfaceName()).Run()
	out, err := exec.Command(o.exePath, "/installtunnelservice", path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("installtunnelservice failed: %s: %w", string(out), err)
	}
	// wireguard.exe /installtunnelservice 异步拉起隧道服务，服务启动时才读取 conf 文件；
	// 此处若立即删除会导致服务报 file not found。清理延迟到 postUp（wgctrl 确认网卡就绪后）
	// 以及 destroyLink（失败/停止时）执行。
	return nil
}

func (o *windowsKernelOps) destroyLink(ifce *defs.WireGuardConfig, log *logrus.Entry) {
	name := ifce.GetInterfaceName()
	if out, err := exec.Command(o.exePath, "/uninstalltunnelservice", name).CombinedOutput(); err != nil {
		log.WithError(err).Warnf("uninstalltunnelservice %s: %s", name, string(out))
	}
	_ = os.Remove(o.confPath(ifce))
}

func (o *windowsKernelOps) postUp(ifce *defs.WireGuardConfig, log *logrus.Entry) (RelayCapability, error) {
	// 网卡就绪且 wgctrl 配置完成后清理临时 conf，缩短明文私钥暴露窗口。
	if err := os.Remove(o.confPath(ifce)); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.WithError(err).Warn("remove tunnel conf after startup failed")
	}
	// Windows kernel 一期不做转发/中继(无 sysctl/iptables 等价实现)
	return RelayCapability{Reason: "windows: relay/forwarding not supported in phase 1"}, nil
}

func (o *windowsKernelOps) preDown(ifce *defs.WireGuardConfig, log *logrus.Entry) {}
