package browser

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func TestOpenersOf_OnlyWhileTheBrowserIsAllItStarted(
	t *testing.T,
) {
	opener, itself := running(2, 1, theOpener), running(3, 2, theBrowser)
	other := running(4, 2, theApp)
	found := []proclist.Entry{itself}

	assert.Equal(t, []proclist.Entry{opener}, openersOf([]proclist.Entry{opener, itself}, found, numbered(1)))
	assert.Empty(t, openersOf([]proclist.Entry{opener, itself, other}, found, numbered(1)))
	assert.Empty(t, openersOf([]proclist.Entry{opener}, nil, numbered(1)))
	assert.Empty(t, openersOf([]proclist.Entry{opener, itself}, found, opener.ProcessID), "the arrow's own command")
}
