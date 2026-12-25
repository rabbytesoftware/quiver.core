package archive

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSlot_Folder_StaysBelowItsOwner(
	t *testing.T,
) {
	assert.Equal(t, filepath.Join("arrow", "_execute"), NewSlot("arrow", "_execute").folder())
	assert.True(t, filepath.IsLocal(NewSlot("..", "../../up").folder()))
}

func TestSlot_Of_IsTheSameMethodOfAnotherOwner(
	t *testing.T,
) {
	assert.Equal(t, NewSlot("next", "_execute"), NewSlot("arrow", "_execute").of("next"))
}
