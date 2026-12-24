package downloadqueue

import "time"

type Option func(
	options *options,
)

func WithClock(
	now func() time.Time,
	alarm func(
		length time.Duration,
		ring func(),
	) (cancel func() bool),
) Option {
	return func(o *options) {
		o.now = now
		o.alarm = alarm
	}
}
