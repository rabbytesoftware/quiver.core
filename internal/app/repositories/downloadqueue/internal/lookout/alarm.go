package lookout

import "time"

type Alarm func(
	length time.Duration,
	ring func(),
) (cancel func() bool)
