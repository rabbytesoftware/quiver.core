package measuring

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWalks_RequestsAtOnceShareOne(
	t *testing.T,
) {
	folders := newFolders()
	w := newWalks(folders)

	first, err := w.join(context.Background(), installed)
	require.NoError(t, err)
	second, err := w.join(context.Background(), installed)
	require.NoError(t, err)
	assert.Same(t, first, second)

	w.leave(installed, first)
	folders.answers <- usage
	<-second.ended

	assert.Equal(t, usage, second.usage)
	require.NoError(t, second.err)
	assert.Len(t, folders.started, 1)
	w.leave(installed, second)
	assert.Empty(t, w.running)
}
