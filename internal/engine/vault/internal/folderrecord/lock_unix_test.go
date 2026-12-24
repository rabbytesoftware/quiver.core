//go:build !windows

package folderrecord

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLock_IsHeldByOneOwnerAtATime(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "folders.json.lock")
	unlock, err := lock(path)
	require.NoError(t, err)
	order := make(chan string, 2)
	second := sync.WaitGroup{}
	second.Go(func() {
		unlockSecond, err := lock(path)
		assert.NoError(t, err)
		order <- "second"
		unlockSecond()
	})

	order <- "first"
	unlock()
	second.Wait()

	assert.Equal(t, "first", <-order)
	assert.Equal(t, "second", <-order)
}

func TestLock_FolderThatIsNotThere(
	t *testing.T,
) {
	_, err := lock(filepath.Join(t.TempDir(), "missing", "folders.json.lock"))

	assert.Error(t, err)
}
