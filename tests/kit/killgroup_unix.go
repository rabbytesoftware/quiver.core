//go:build integration && (darwin || linux)

package kit

import "syscall"

func KillGroup(
	pid int,
) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}
