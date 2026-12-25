package recording

import "errors"

var (
	ErrNoFile   = errors.New("recording: no file")
	errNotAFile = errors.New("recording: something else is in the place of the file")
)
