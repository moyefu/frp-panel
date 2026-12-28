//go:build !windows

package agent

import (
	"context"
	"fmt"
)

func installWireGuard(_ context.Context, _, _ string) (string, bool, error) {
	return "", false, fmt.Errorf("remote WireGuard installer is only supported on Windows agents")
}
