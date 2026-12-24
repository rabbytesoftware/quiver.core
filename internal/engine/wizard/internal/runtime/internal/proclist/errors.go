package proclist

import "errors"

var (
	ErrNotRunning = errors.New("proclist: no such process")
	errUnreadable = errors.New("proclist: the answer of the system can't be read")
)
