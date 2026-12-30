package upgrade

import (
	"os"
	"sync"
)

var (
	gracefulShutdownMu sync.RWMutex
	gracefulShutdownFn func()
)

// SetGracefulShutdownFunc registers a callback invoked when a direct-process
// upgrade on Windows asks the running agent to shut down gracefully.
func SetGracefulShutdownFunc(fn func()) {
	gracefulShutdownMu.Lock()
	gracefulShutdownFn = fn
	gracefulShutdownMu.Unlock()
}

func triggerGracefulShutdown() {
	gracefulShutdownMu.RLock()
	fn := gracefulShutdownFn
	gracefulShutdownMu.RUnlock()
	if fn != nil {
		fn()
		return
	}
	os.Exit(0)
}
