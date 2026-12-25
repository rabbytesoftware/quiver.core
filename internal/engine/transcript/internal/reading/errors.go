package reading

import "errors"

var ErrPassed = errors.New("reading: text was removed before it was read")
