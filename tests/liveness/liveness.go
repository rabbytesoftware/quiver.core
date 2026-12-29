package liveness

import (
	"fmt"
	"math"
	"slices"
	"testing"

	psprocess "github.com/shirou/gopsutil/v3/process"
	"github.com/stretchr/testify/require"
)

func IsAlive(
	t testing.TB,
	pid int,
) bool {
	t.Helper()
	runs, err := look(pid)
	require.NoError(t, err)
	return runs
}

func look(
	pid int,
) (bool, error) {
	if pid <= 0 || pid > math.MaxInt32 {
		return false, fmt.Errorf("look at program %d: no such number", pid)
	}
	program := &psprocess.Process{Pid: int32(pid)}
	exists, err := psprocess.PidExists(program.Pid)
	if err != nil || !exists {
		return false, err
	}
	status, unread := program.Status()
	if unread == nil {
		return !slices.Contains(status, psprocess.Zombie), nil
	}
	exists, err = psprocess.PidExists(program.Pid)
	if err != nil || !exists {
		return false, err
	}
	return false, fmt.Errorf("look at program %d: %w", pid, unread)
}
