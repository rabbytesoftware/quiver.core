package strategies

import (
	"errors"
	"time"
)

var ErrTooSlow = errors.New("the server sends too slowly")

type speedFloor struct {
	lowest   int64
	limit    time.Duration
	since    time.Time
	received int64
}

func newSpeedFloor(
	lowest int64,
	limit time.Duration,
) *speedFloor {
	return &speedFloor{lowest: lowest, limit: limit, since: time.Now()}
}

func (f *speedFloor) count(
	received int,
) error {
	f.received += int64(received)
	elapsed := time.Since(f.since)
	if elapsed < f.limit {
		return nil
	}
	if float64(f.received) < float64(f.lowest)*elapsed.Seconds() {
		return ErrTooSlow
	}
	f.since = time.Now()
	f.received = 0
	return nil
}
