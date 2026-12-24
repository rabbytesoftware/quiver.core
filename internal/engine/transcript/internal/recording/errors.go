package recording

import "errors"

var (
	ErrNoFile   = errors.New("recording: no file")
	errNotAFile = errors.New("recording: something else is in the place of the file")

	errNameTaken = errors.New("recording: the older half still has the name of its copy")
)
