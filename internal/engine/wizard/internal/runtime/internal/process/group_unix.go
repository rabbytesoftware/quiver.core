//go:build darwin || linux

package process

import (
	"context"
	"errors"
	"fmt"
	stdruntime "runtime"
	"slices"
	"syscall"

	psprocess "github.com/shirou/gopsutil/v3/process"
)

func membersOf(
	ctx context.Context,
	leader int,
) ([]int, error) {
	pids, err := psprocess.PidsWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}

	members := []int{leader}
	for _, pid := range pids {
		group, err := syscall.Getpgid(int(pid))
		if err != nil || group != leader || int(pid) == leader {
			continue
		}
		members = append(members, int(pid))
	}
	return members, nil
}

func anyRuns(
	ctx context.Context,
	leader int,
	members []int,
) bool {
	err := syscall.Kill(-leader, 0)
	if errors.Is(err, syscall.ESRCH) {
		return false
	}
	signalSkipsZombies := stdruntime.GOOS == "darwin"
	if err == nil && signalSkipsZombies {
		return true
	}
	return slices.ContainsFunc(members, func(
		pid int,
	) bool {
		status, err := lookupOf(pid).StatusWithContext(ctx)
		return err == nil && !slices.Contains(status, psprocess.Zombie)
	})
}
