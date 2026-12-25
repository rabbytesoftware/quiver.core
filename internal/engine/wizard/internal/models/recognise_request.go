package models

import "time"

type RecogniseRequest struct {
	PID     int
	WorkDir string
	Before  time.Time
}
