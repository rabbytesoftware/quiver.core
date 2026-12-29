package strategies

import "time"

type grant struct {
	network network
	until   time.Time
}
