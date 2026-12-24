//go:build linux

package recording

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const over = "\x00"

func TestBeginAfter_TheLastLineComesWhileTheRestIsAdded_IsKeptToo(
	t *testing.T,
) {
	flood := strings.Repeat("a", 3*block)
	r, root := printed(t, flood)
	r.half = int64(len(flood))
	path := filepath.Join(root.Name(), "one.old-1-0")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	pipe, err := os.OpenFile(path, os.O_RDWR, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pipe.Close() })
	begun := make(chan error, 1)
	go func() {
		_, err := r.beginAfter(root, view{}, copiedFrom(1, 0))
		_, _ = pipe.WriteString(over)
		begun <- err
	}()

	added := bufio.NewReader(pipe)
	_, err = added.Peek(1)
	require.NoError(t, err)
	file, err := root.OpenFile("one.log", os.O_WRONLY|os.O_APPEND, 0)
	require.NoError(t, err)
	_, err = file.WriteString("last\n")
	require.NoError(t, err)
	require.NoError(t, file.Close())
	kept, err := added.ReadString(over[0])

	require.NoError(t, err)
	require.NoError(t, <-begun)
	assert.True(t, flood+"last\n"+over == kept, "%d bytes are kept", len(kept))
	assert.Equal(t, r.base, r.olderEnd)
}
