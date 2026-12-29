//go:build darwin || linux

package group

import (
	"context"
	"errors"
	"fmt"
	stdruntime "runtime"
	"slices"
	"syscall"

	psprocess "github.com/shirou/gopsutil/v3/process"
)

func addressOf(
	pid int,
) int {
	group, err := syscall.Getpgid(pid)
	if err == nil && group != pid {
		return pid
	}
	return -pid
}

func membersOf(
	ctx context.Context,
	leader int32,
) ([]int32, error) {
	pids, err := psprocess.PidsWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}

	members := []int32{leader}
	for _, pid := range pids {
		group, err := syscall.Getpgid(int(pid))
		if err != nil || group != int(leader) || pid == leader {
			continue
		}
		members = append(members, pid)
	}
	return members, nil
}

func anyRuns(
	ctx context.Context,
	leader int32,
	members []int32,
) bool {
	err := syscall.Kill(addressOf(int(leader)), 0)
	if errors.Is(err, syscall.ESRCH) {
		return false
	}
	signalSkipsZombies := stdruntime.GOOS == "darwin"
	if err == nil && signalSkipsZombies {
		return true
	}
	return slices.ContainsFunc(members, func(
		pid int32,
	) bool {
		status, err := (&psprocess.Process{Pid: pid}).StatusWithContext(ctx)
		return err == nil && !slices.Contains(status, psprocess.Zombie)
	})
}
