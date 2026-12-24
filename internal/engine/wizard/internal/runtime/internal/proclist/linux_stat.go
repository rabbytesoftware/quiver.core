//go:build linux

package proclist

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	ticksPerSecond = 100
	stateField     = 0
	parentField    = 1
	groupField     = 2
	startField     = 19
	endedStates    = "ZXx"
	birthMark      = "/"
)

type stat struct {
	pid      int
	name     string
	parent   int
	group    int
	ticks    int64
	hasEnded bool
}

func newStat(
	name string,
	fields []string,
) (stat, error) {
	pid, pidErr := strconv.Atoi(name)
	parent, parentErr := strconv.Atoi(fields[parentField])
	group, groupErr := strconv.Atoi(fields[groupField])
	ticks, startErr := strconv.ParseInt(fields[startField], 10, 64)
	if err := errors.Join(pidErr, parentErr, groupErr, startErr); err != nil {
		return stat{}, fmt.Errorf("proclist: process %s: %w", name, err)
	}
	hasEnded := strings.Contains(endedStates, fields[stateField])
	return stat{pid: pid, parent: parent, group: group, ticks: ticks, hasEnded: hasEnded}, nil
}

func (s stat) identity(
	boot string,
) domainRuntime.ProcessID {
	return domainRuntime.ProcessID{PID: s.pid, Birth: boot + birthMark + strconv.FormatInt(s.ticks, 10)}
}

func (s stat) startedAt() time.Time {
	return time.Unix(0, s.ticks*int64(time.Second/ticksPerSecond))
}

func beganAfter(
	one domainRuntime.ProcessID,
	other domainRuntime.ProcessID,
) bool {
	boot, ticks, _ := strings.Cut(one.Birth, birthMark)
	otherBoot, otherTicks, _ := strings.Cut(other.Birth, birthMark)
	began, err := strconv.ParseInt(ticks, 10, 64)
	otherBegan, otherErr := strconv.ParseInt(otherTicks, 10, 64)
	return errors.Join(err, otherErr) == nil && boot == otherBoot && began >= otherBegan
}
