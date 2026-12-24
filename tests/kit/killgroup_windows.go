//go:build integration && windows

package kit

import "os"

func KillGroup(
	pid int,
) {
	if pid <= 0 {
		return
	}
	if proc, err := os.FindProcess(pid); err == nil {
		_ = proc.Kill()
	}
}
