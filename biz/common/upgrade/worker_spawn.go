package upgrade

import (
	"fmt"
	"os"
	"path/filepath"
)

func detachedStdioFiles(inheritRegular bool) ([]*os.File, func()) {
	devnull, _ := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	cleanup := func() {
		if devnull != nil {
			_ = devnull.Close()
		}
	}
	fallback := func(f *os.File) *os.File {
		if devnull != nil {
			return devnull
		}
		return f
	}
	pickOutput := func(f *os.File) *os.File {
		if inheritRegular && f != nil {
			if info, err := f.Stat(); err == nil && info.Mode().IsRegular() {
				return f
			}
		}
		return fallback(f)
	}
	return []*os.File{
		fallback(os.Stdin),
		pickOutput(os.Stdout),
		pickOutput(os.Stderr),
	}, cleanup
}

// spawnDetachedProcess 使用 os.StartProcess 拉起脱离当前会话的独立进程，并在启动后立即 Release。
func spawnDetachedProcess(exePath string, argv []string, workDir string, env []string, inheritRegularStdio bool) (int, error) {
	if len(exePath) == 0 {
		return 0, fmt.Errorf("exePath is empty")
	}
	if len(argv) == 0 {
		argv = []string{exePath}
	}
	if len(workDir) == 0 {
		workDir = filepath.Dir(exePath)
	}
	if len(env) == 0 {
		env = os.Environ()
	}

	files, cleanup := detachedStdioFiles(inheritRegularStdio)
	defer cleanup()

	attr := &os.ProcAttr{
		Dir:   workDir,
		Env:   env,
		Files: files,
	}
	applyDetachAttr(attr)

	p, err := os.StartProcess(exePath, argv, attr)
	if err != nil {
		return 0, err
	}
	pid := p.Pid
	_ = p.Release()
	return pid, nil
}

// spawnWorkerWithStdio 使用 os.StartProcess 拉起独立升级 worker。
func spawnWorkerWithStdio(exePath, planPath string, inheritRegularStdio bool) error {
	if len(exePath) == 0 || len(planPath) == 0 {
		return fmt.Errorf("exePath/planPath is empty")
	}
	argv := []string{exePath, "__upgrade-worker", "--plan", planPath}
	_, err := spawnDetachedProcess(exePath, argv, filepath.Dir(exePath), os.Environ(), inheritRegularStdio)
	return err
}

// spawnWorker 使用 os.StartProcess 拉起独立 worker（不使用 exec 包）
func spawnWorker(exePath string, planPath string) error {
	return spawnWorkerWithStdio(exePath, planPath, false)
}
