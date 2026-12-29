package process

import (
	"math"

	psprocess "github.com/shirou/gopsutil/v3/process"
)

func lookupOf(
	pid int,
) *psprocess.Process {
	if pid <= 0 || pid > math.MaxInt32 {
		return &psprocess.Process{}
	}
	return &psprocess.Process{Pid: int32(pid)}
}
