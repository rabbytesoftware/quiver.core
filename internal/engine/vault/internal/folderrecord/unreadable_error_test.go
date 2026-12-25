package folderrecord_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

func TestUnreadableError(
	t *testing.T,
) {
	err := &folderrecord.UnreadableError{Path: "/n/folders.json", Backup: "/n/folders.json.bak", Cause: os.ErrPermission}

	assert.ErrorIs(t, err, folderrecord.ErrUnreadable)
	assert.ErrorIs(t, err, os.ErrPermission)
	assert.Equal(t, map[string]any{"path": "/n/folders.json", "backup": "/n/folders.json.bak"}, err.Detail())
	assert.EqualError(t, err, "the list of arrow folders can't be read: /n/folders.json: permission denied; "+
		"put a good copy back in its place, such as /n/folders.json.bak, and don't delete either of them")
}
