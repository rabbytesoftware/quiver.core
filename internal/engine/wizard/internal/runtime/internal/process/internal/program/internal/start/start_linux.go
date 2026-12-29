package start

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v3/common"
	"github.com/shirou/gopsutil/v3/host"
)

const (
	nowhere          = "/dev/null"
	startSeparator   = "/"
	millisPerSecond  = 1000
	bootTimeRounding = 2
)

var errNoBootID = errors.New("the running boot has no id")

func markOfThisBoot(
	ctx context.Context,
) (func(created int64) string, error) {
	boot, err := bootID(ctx)
	if err != nil {
		return nil, fmt.Errorf("read boot id: %w", err)
	}
	bootTime, err := host.BootTimeWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read boot time: %w", err)
	}

	return func(
		created int64,
	) string {
		secondsSinceBoot := float64(created/millisPerSecond) - float64(bootTime)
		return boot + startSeparator + strconv.FormatFloat(secondsSinceBoot, 'f', 0, 64)
	}, nil
}

func bootID(
	ctx context.Context,
) (string, error) {
	onlyBootID := context.WithValue(ctx, common.EnvKey, common.EnvMap{
		common.HostSysEnvKey: nowhere,
		common.HostEtcEnvKey: nowhere,
	})
	id, err := host.HostIDWithContext(onlyBootID)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", errNoBootID
	}
	return id, nil
}

func isSame(
	saved string,
	seen string,
) bool {
	savedBoot, savedSeconds, _ := strings.Cut(saved, startSeparator)
	seenBoot, seenSeconds, _ := strings.Cut(seen, startSeparator)
	if savedBoot != seenBoot {
		return false
	}
	savedAt, savedErr := strconv.ParseFloat(savedSeconds, 64)
	seenAt, seenErr := strconv.ParseFloat(seenSeconds, 64)
	if errors.Join(savedErr, seenErr) != nil {
		return false
	}
	return math.Abs(savedAt-seenAt) <= bootTimeRounding
}
