package meter

import (
	"math"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const newestShare = 0.3

type reading struct {
	progress downloadjob.Progress
	since    time.Time
	base     int64
	rate     float64
}

func (r reading) with(
	progress downloadjob.Progress,
	now time.Time,
) reading {
	if r.since.IsZero() {
		r.since = now
		r.base = progress.Received
	}
	r.progress = progress
	return r
}

func (r reading) sizedAs(
	progress downloadjob.Progress,
) bool {
	if r.progress.Files != progress.Files || (r.progress.Total == nil) != (progress.Total == nil) {
		return false
	}
	return progress.Total == nil || *r.progress.Total == *progress.Total
}

func (r reading) sampled(
	now time.Time,
) reading {
	newest := float64(max(r.progress.Received-r.base, 0)) / now.Sub(r.since).Seconds()
	if r.rate > 0 {
		newest = newestShare*newest + (1-newestShare)*r.rate
	}
	return reading{progress: r.progress, since: now, base: r.progress.Received, rate: newest}
}

func (r reading) progressWithRate() downloadjob.Progress {
	progress := r.progress
	progress.Rate = int64(r.rate)
	if progress.Total == nil || progress.Rate <= 0 {
		return progress
	}
	left := float64(max(*progress.Total-progress.Received, 0))
	progress.ETASeconds = new(int64(math.Ceil(left / float64(progress.Rate))))
	return progress
}
