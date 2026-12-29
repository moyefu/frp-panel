//go:build windows

package agent

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/frp-panel/utils/logger"
)

func decodeMsiexecOutput(raw []byte) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	// msiexec.exe commonly writes UTF-16LE text on Windows.
	if len(raw) >= 2 && len(raw)%2 == 0 && (bytes.HasPrefix(raw, []byte{0xFF, 0xFE}) || bytes.IndexByte(raw, 0) >= 0) {
		data := raw
		if bytes.HasPrefix(data, []byte{0xFF, 0xFE}) {
			data = data[2:]
		}
		u16 := make([]uint16, 0, len(data)/2)
		for i := 0; i+1 < len(data); i += 2 {
			u16 = append(u16, binary.LittleEndian.Uint16(data[i:i+2]))
		}
		return strings.TrimSpace(string(utf16.Decode(u16)))
	}
	return strings.TrimSpace(strings.ToValidUTF8(string(trimmed), "?"))
}

func normalizeWindowsMsiPath(p string) string {
	native := filepath.Clean(filepath.FromSlash(p))
	if abs, err := filepath.Abs(native); err == nil && abs != "" {
		return abs
	}
	return native
}

func installWireGuard(ctx context.Context, downloadURL, httpProxy string) (exePath string, alreadyInstalled bool, err error) {
	if existing := bizupgrade.FindWindowsWireGuardExe(); existing != "" {
		bizupgrade.ReportInstallProgress(ctx, bizupgrade.InstallProgress{
			Component:      bizupgrade.ComponentWireGuard,
			Phase:          bizupgrade.InstallPhaseSucceeded,
			Percent:        100,
			ExecutablePath: existing,
			Message:        "already installed",
			FinishedAtMs:   time.Now().UnixMilli(),
		})
		return existing, true, nil
	}

	msiURL, err := resolveWindowsWireGuardMSIURL(runtime.GOARCH, downloadURL)
	if err != nil {
		return "", false, err
	}
	if proxy := strings.TrimSpace(httpProxy); proxy != "" {
		if _, err := validateHTTPDownloadURL(proxy); err != nil {
			return "", false, fmt.Errorf("invalid http proxy: %w", err)
		}
	}

	bizupgrade.ReportInstallProgress(ctx, bizupgrade.InstallProgress{
		Component:   bizupgrade.ComponentWireGuard,
		Phase:       bizupgrade.InstallPhaseStarting,
		DownloadURL: msiURL,
	})
	logger.Logger(ctx).Infof("downloading WireGuard for Windows MSI from %s", msiURL)
	downloadedPath, err := utils.DownloadFileWithProgress(
		ctx,
		msiURL,
		strings.TrimSpace(httpProxy),
		bizupgrade.NewDownloadProgressEmitter(ctx, bizupgrade.ComponentWireGuard, msiURL),
	)
	if err != nil {
		return "", false, fmt.Errorf("download WireGuard installer failed: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(filepath.Dir(downloadedPath))
	}()

	msiPath := normalizeWindowsMsiPath(downloadedPath)
	if !strings.EqualFold(filepath.Ext(msiPath), ".msi") {
		renamed := msiPath + ".msi"
		if err := os.Rename(msiPath, renamed); err != nil {
			return "", false, fmt.Errorf("prepare WireGuard installer file failed: %w", err)
		}
		msiPath = renamed
	}

	bizupgrade.ReportInstallProgress(ctx, bizupgrade.InstallProgress{
		Component:   bizupgrade.ComponentWireGuard,
		Phase:       bizupgrade.InstallPhaseInstalling,
		DownloadURL: msiURL,
		Percent:     85,
	})
	logger.Logger(ctx).Infof("installing WireGuard for Windows silently via msiexec: %s", msiPath)
	cmd := exec.CommandContext(ctx, "msiexec.exe", "/i", msiPath, "/qn", "/norestart", "DO_NOT_LAUNCH=1")
	output, runErr := cmd.CombinedOutput()
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 3010 {
			logger.Logger(ctx).Warn("WireGuard MSI installed with exit code 3010 (reboot recommended)")
		} else {
			return "", false, fmt.Errorf("msiexec failed: %v (output: %s)", runErr, decodeMsiexecOutput(output))
		}
	}

	bizupgrade.ReportInstallProgress(ctx, bizupgrade.InstallProgress{
		Component:   bizupgrade.ComponentWireGuard,
		Phase:       bizupgrade.InstallPhaseVerifying,
		DownloadURL: msiURL,
		Percent:     95,
	})
	installed := bizupgrade.FindWindowsWireGuardExe()
	if installed == "" {
		return "", false, fmt.Errorf("WireGuard installer finished but wireguard.exe was not found")
	}
	bizupgrade.ReportInstallProgress(ctx, bizupgrade.InstallProgress{
		Component:      bizupgrade.ComponentWireGuard,
		Phase:          bizupgrade.InstallPhaseSucceeded,
		DownloadURL:    msiURL,
		Percent:        100,
		ExecutablePath: installed,
		FinishedAtMs:   time.Now().UnixMilli(),
	})
	return installed, false, nil
}
