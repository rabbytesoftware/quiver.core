package folderrecord_test

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

func TestFolderRecord_Hold_IsHeldByOneOwnerAtATime(
	t *testing.T,
) {
	dir := t.TempDir()
	release, err := folderrecord.New(dir).Hold(t.Context(), rowA, rowB, rowA)
	require.NoError(t, err)
	order := make(chan string, 2)
	second := sync.WaitGroup{}
	second.Go(func() {
		releaseSecond, err := folderrecord.New(dir).Hold(t.Context(), rowB)
		assert.NoError(t, err)
		order <- "second"
		releaseSecond()
	})

	order <- "first"
	release()
	second.Wait()

	assert.Equal(t, []string{"first", "second"}, []string{<-order, <-order})
}

func TestFolderRecord_Hold_Failure(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(
			t *testing.T,
			dir string,
		)
	}{
		{name: "a file in the way of the folder", arrange: writes("folders.json.locks", "")},
		{name: "a folder in the way of the second lock", arrange: makes("folders.json.locks", "8")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.arrange(t, dir)

			_, err := folderrecord.New(dir).Hold(t.Context(), rowA, rowB)

			require.ErrorContains(t, err, "folder record: hold")
			assert.NoFileExists(t, filepath.Join(dir, "folders.json"))
		})
	}
}
