package proclist

import "time"

type Entry struct {
	PID       int
	StartedAt time.Time
	Path      string
}
