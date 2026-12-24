package download

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopyUntilCancelled(
	t *testing.T,
) {
	content := bytes.Repeat([]byte("a"), copiedAtOnce+1)
	var copied bytes.Buffer

	require.NoError(t, copyUntilCancelled(t.Context(), &copied, bytes.NewReader(content)))
	assert.True(t, bytes.Equal(content, copied.Bytes()))

	broken := errors.New("broken")
	require.ErrorIs(t, copyUntilCancelled(t.Context(), io.Discard, iotest.ErrReader(broken)), broken)
}

type cancelling struct {
	cancel context.CancelFunc
}

func (c cancelling) Read(
	chunk []byte,
) (int, error) {
	c.cancel()
	return len(chunk), nil
}

func TestCopyUntilCancelled_EndsInTheMiddleOfABigFile(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())

	err := copyUntilCancelled(ctx, io.Discard, cancelling{cancel: cancel})

	require.ErrorIs(t, err, context.Canceled)
}
