package stopping

import "errors"

var ErrNotRecognised = errors.New("wizard: the program was started by an earlier version of Quiver and can't be recognised, so it isn't ended")
