//go:build linux

package proclist

import (
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFolderOf_IsWhereItWorks(
	t *testing.T,
) {
	here, err := os.Getwd()
	require.NoError(t, err)

	assert.Equal(t, here, folderOf(os.Getpid()))
	assert.Empty(t, folderOf(0))
}

func TestArgumentsOf_AreTheWordsItWasStartedWith(
	t *testing.T,
) {
	assert.Equal(t, slices.Concat(os.Args, []string{""}), argumentsOf(os.Getpid()))
	assert.Nil(t, argumentsOf(0))
}
