package strategies

import "time"

type grant struct {
	client string
	until  time.Time
}
