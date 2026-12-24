package appwatch

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/config"
)

const defaultInterval = 5 * time.Second

func Interval(
	override *time.Duration,
) time.Duration {
	if override != nil {
		return *override
	}
	return parsed(config.GetArrows().AppWatchInterval)
}

func parsed(
	raw string,
) time.Duration {
	interval, err := time.ParseDuration(raw)
	if err != nil || interval < 0 {
		return defaultInterval
	}
	return interval
}
