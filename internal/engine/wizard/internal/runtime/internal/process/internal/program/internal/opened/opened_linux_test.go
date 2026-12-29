package opened

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOldestOf_ItsFileWasReplaced_IsStillTheApp(
	t *testing.T,
) {
	app := placeApp(t)
	pid := open(t, app)
	require.NoError(t, os.Remove(app))
	require.NoError(t, os.WriteFile(app, []byte("the next version"), 0o600))

	found, err := OldestOf(context.Background(), []string{app})

	require.NoError(t, err)
	assert.Equal(t, map[string]int32{app: pid}, found)
}
