package vault

import (
	"errors"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

var (
	ErrNotCached         = errors.New("vault: manifest not cached")
	ErrStale             = errors.New("vault: manifest cache is stale")
	ErrInvalidNamespace  = errors.New("vault: invalid namespace")
	ErrClosed            = errors.New("vault: index is closed")
	ErrWorkDirCollision  = errors.New("vault: workdir collides with another identity")
	ErrWorkDirTaken      = errors.New("vault: the new name already keeps files in a recorded folder")
	ErrFoldersNotKept    = errors.New("vault: the folders of an earlier layout aren't recorded yet")
	ErrFoldersUnreadable = folderrecord.ErrUnreadable
	ErrConfirmedAbsent   = errors.New("vault: manifest confirmed absent")
)
