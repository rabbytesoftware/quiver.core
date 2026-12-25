package discovery

import "time"

type tally struct {
	verified int
	skipped  int
	waits    map[string]time.Duration
}
