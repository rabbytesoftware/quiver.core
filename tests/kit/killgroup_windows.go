//go:build integration && windows

package kit

import (
	"os/exec"
	"strconv"
)

func killProcessGroup(
	pid int,
) {
	if pid <= 0 {
		return
	}
	_ = exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid)).Run()
}
