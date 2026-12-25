//go:build windows

package proclist

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestArgumentsOf_AreTheWordsItWasStartedWith(
	t *testing.T,
) {
	assert.Equal(t, os.Args, argumentsOf(os.Getpid()))
	assert.Nil(t, argumentsOf(0))
}

func TestFolderOf_NobodySaysIt(
	t *testing.T,
) {
	assert.Empty(t, folderOf(os.Getpid()))
}
