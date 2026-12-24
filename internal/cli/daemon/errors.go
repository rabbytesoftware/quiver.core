package daemon

import "errors"

var ErrNotAnswering = errors.New("daemon: Core is running but doesn't answer")
