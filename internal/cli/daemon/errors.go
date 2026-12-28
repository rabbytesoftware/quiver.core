package daemon

import "errors"

var ErrStillStarting = errors.New("daemon: Core is still starting")
