package runtime

import "time"

type Ticker func(
	every time.Duration,
) (<-chan time.Time, func())

func NewTicker(
	every time.Duration,
) (<-chan time.Time, func()) {
	ticker := time.NewTicker(every)
	return ticker.C, ticker.Stop
}
