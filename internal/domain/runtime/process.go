package runtime

import "time"

type Process struct {
	PID          int       `json:"pid"`
	StartedAt    time.Time `json:"startedAt"`
	HasInterface bool      `json:"hasInterface,omitempty"`
}
