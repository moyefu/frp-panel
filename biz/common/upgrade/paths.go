package upgrade

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func validateResolvedTargetPath(path string) error {
	if strings.HasSuffix(path, " (deleted)") {
		return fmt.Errorf("current executable path %q has been unlinked/replaced on disk; restart the process first or specify target_path explicitly", path)
	}
	if strings.HasPrefix(filepath.Base(path), ".nfs") {
		return fmt.Errorf("current executable path %q is an NFS silly-rename file (the binary was replaced while still running); restart the process first or specify target_path explicitly", path)
	}
	return nil
}

func resolveTargetPath(targetPath string) (string, error) {
	implicit := len(targetPath) == 0
	if implicit {
		exePath, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("获取当前执行文件失败: %w", err)
		}
		// 优先解析符号链接，确保替换真实文件
		if realPath, err := filepath.EvalSymlinks(exePath); err == nil && len(realPath) > 0 {
			exePath = realPath
		}
		targetPath = exePath
	}
	if abs, err := filepath.Abs(targetPath); err == nil {
		targetPath = abs
	}
	if implicit {
		if err := validateResolvedTargetPath(targetPath); err != nil {
			return "", err
		}
	}
	return targetPath, nil
}

func stagePathForTarget(targetPath string) string {
	return targetPath + ".new"
}
