package vault

import "errors"

var (
	ErrNotCached        = errors.New("vault: manifest not cached")
	ErrStale            = errors.New("vault: manifest cache is stale")
	ErrInvalidNamespace = errors.New("vault: invalid namespace")
	ErrClosed           = errors.New("vault: index is closed")
	ErrWorkDirCollision = errors.New("vault: workdir collides with another identity")
	ErrWorkDirTaken     = errors.New("vault: the new name already keeps files in a recorded folder")
	ErrConfirmedAbsent  = errors.New("vault: manifest confirmed absent")
)
