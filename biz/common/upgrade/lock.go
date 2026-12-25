//go:build windows

package upgrade

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/sys/windows"
)

type unlockFn func()

// Windows 使用内核级 LockFileEx 非阻塞排他锁：
// 1. 进程崩溃或被强制结束时内核会自动释放锁，不会残留“死锁文件”。
// 2. 不使用 O_EXCL，即使旧版本残留了 0 字节 upgrade.lock 也能正常复用并加锁。
func lock(workDir string) (unlockFn, error) {
	if len(workDir) == 0 {
		workDir = defaultWorkDir()
	}
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return nil, fmt.Errorf("create work dir failed: %w", err)
	}

	lockPath := filepath.Join(workDir, "upgrade.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("open lock file failed: %w", err)
	}

	var ol windows.Overlapped
	if err := windows.LockFileEx(
		windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0,
		1,
		0,
		&ol,
	); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("upgrade already in progress: %w", err)
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			var unlockOL windows.Overlapped
			_ = windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &unlockOL)
			_ = f.Close()
			_ = os.Remove(lockPath)
		})
	}, nil
}
