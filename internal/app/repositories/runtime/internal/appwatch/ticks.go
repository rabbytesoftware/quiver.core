package appwatch

import "time"

type Ticks func() (<-chan time.Time, func())

func Every(
	interval time.Duration,
) Ticks {
	if interval <= 0 {
		return nil
	}
	return func() (<-chan time.Time, func()) {
		ticker := time.NewTicker(interval)
		return ticker.C, ticker.Stop
	}
}
