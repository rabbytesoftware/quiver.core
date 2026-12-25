package scratch

import (
	"testing"

	"github.com/go-git/go-billy/v5/memfs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFile_ReadsWhatItWrote(
	t *testing.T,
) {
	d := &disk{Filesystem: memfs.New(), budget: &budget{limit: 6, ended: noEnd}}
	written, err := d.Create("a")
	require.NoError(t, err)
	_, err = written.Write([]byte("abcdef"))
	require.NoError(t, err)
	read, err := d.Open("a")
	require.NoError(t, err)
	start, middle := make([]byte, 2), make([]byte, 2)

	_, reading := read.Read(start)
	_, readingAt := read.ReadAt(middle, 2)
	_, writing := written.Write([]byte("g"))

	require.NoError(t, reading)
	require.NoError(t, readingAt)
	assert.Equal(t, "ab", string(start))
	assert.Equal(t, "cd", string(middle))
	assert.ErrorIs(t, writing, ErrFull)
}
