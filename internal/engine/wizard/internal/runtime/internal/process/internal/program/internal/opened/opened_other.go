//go:build linux || windows

package opened

import (
	"context"
	"fmt"
	"strings"

	psprocess "github.com/shirou/gopsutil/v3/process"
)

const replaced = " (deleted)"

func pathsOf(
	ctx context.Context,
	_ []string,
) (map[int32]string, error) {
	pids, err := psprocess.PidsWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("list programs: %w", err)
	}

	paths := make(map[int32]string, len(pids))
	for _, pid := range pids {
		path, err := (&psprocess.Process{Pid: pid}).ExeWithContext(ctx)
		if err != nil {
			continue
		}
		paths[pid] = strings.TrimSuffix(path, replaced)
	}
	return paths, nil
}
