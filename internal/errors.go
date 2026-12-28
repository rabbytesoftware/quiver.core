package internal

import "errors"

var ErrHomeInUse = errors.New("internal: another Quiver Core is using this folder")
