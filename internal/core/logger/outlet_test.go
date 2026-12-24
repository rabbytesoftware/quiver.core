package logger

import (
	"bytes"
	"io"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOutlet_Close_WaitsForWhatIsStillToBeWritten(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		var read bytes.Buffer
		o := newOutlet(&read)
		line := []byte("line\n")
		for range keptLines / 2 {
			_, err := o.Write(line)
			require.NoError(t, err)
		}

		require.NoError(t, o.Close())
		_, err := o.Write([]byte("after the end\n"))

		require.NoError(t, err)
		require.NoError(t, o.Close(), "a second time is harmless")
		assert.Equal(t, bytes.Repeat(line, keptLines/2), read.Bytes())
	})
}

func TestOutlet_AReaderThatDoesNotReadHoldsNobodyUp(
	t *testing.T,
) {
	reader, writer := io.Pipe()
	defer reader.Close()
	o := newOutlet(writer)
	for range 3 * keptLines {
		written, err := o.Write([]byte("line\n"))
		require.NoError(t, err)
		require.Equal(t, len("line\n"), written)
	}

	assert.NoError(t, o.Close())
}
