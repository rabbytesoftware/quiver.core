package transcript

import "errors"

var (
	ErrNotRecorded = errors.New("transcript: nothing recorded for that method")
	ErrStopped     = errors.New("transcript: stopped")
)
