//go:build linux

package proclist_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func TestFolderOf_IsWhereItWorks(
	t *testing.T,
) {
	here, err := os.Getwd()
	require.NoError(t, err)

	assert.Equal(t, here, proclist.FolderOf(os.Getpid()))
	assert.Empty(t, proclist.FolderOf(0))
}
