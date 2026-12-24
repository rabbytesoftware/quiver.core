package starter

import "errors"

var ErrNotAnID = errors.New("starter: " + variable + " is not at most 64 letters, digits and hyphens")
