package opened

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	psprocess "github.com/shirou/gopsutil/v3/process"
)

func OldestOf(
	ctx context.Context,
	executables []string,
) (map[string]int32, error) {
	running, err := pathsOf(ctx, executables)
	if err != nil {
		return nil, err
	}

	oldest := make(map[string]int32)
	for pid, path := range running {
		executable := among(executables, path)
		if executable == "" || !isOlder(ctx, pid, oldest[executable]) {
			continue
		}
		oldest[executable] = pid
	}
	return oldest, nil
}

func among(
	executables []string,
	path string,
) string {
	for _, executable := range executables {
		if isSameFile(executable, path) {
			return executable
		}
	}
	return ""
}

func isSameFile(
	executable string,
	path string,
) bool {
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Base(executable), filepath.Base(path)) {
		return false
	}
	wanted, err := os.Stat(executable)
	if err != nil {
		return false
	}
	seen, err := os.Stat(path)
	return err == nil && os.SameFile(wanted, seen)
}

func isOlder(
	ctx context.Context,
	pid int32,
	known int32,
) bool {
	if known == 0 {
		return true
	}
	created, err := (&psprocess.Process{Pid: pid}).CreateTimeWithContext(ctx)
	if err != nil {
		return false
	}
	knownCreated, err := (&psprocess.Process{Pid: known}).CreateTimeWithContext(ctx)
	return err != nil || created < knownCreated || created == knownCreated && pid < known
}
