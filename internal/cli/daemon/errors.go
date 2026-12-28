package daemon

import "errors"

var (
	ErrNotAnswering  = errors.New("daemon: Core is running but doesn't answer")
	ErrStillStarting = errors.New("daemon: Core is still starting")
	ErrEarlierCore   = errors.New("daemon: the Core that runs is an earlier version that can't be recognised, so it isn't stopped")
)
