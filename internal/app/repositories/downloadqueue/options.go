package downloadqueue

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/lookout"
)

type options struct {
	now   func() time.Time
	alarm lookout.Alarm
}

func optionsOf(
	opts []Option,
) options {
	chosen := options{now: time.Now, alarm: systemAlarm}
	for _, apply := range opts {
		apply(&chosen)
	}
	return chosen
}

func systemAlarm(
	length time.Duration,
	ring func(),
) (cancel func() bool) {
	return time.AfterFunc(length, ring).Stop
}
