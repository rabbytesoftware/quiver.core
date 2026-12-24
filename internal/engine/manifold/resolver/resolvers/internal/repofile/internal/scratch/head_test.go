package scratch

import (
	"encoding/binary"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHead_SecondNumber(
	t *testing.T,
) {
	const base, file = 300, 5 << 30
	sizes := binary.AppendUvarint(binary.AppendUvarint(nil, base), file)
	whole, cut := &head{}, &head{}
	for _, part := range [][]byte{sizes[:1], append(sizes[1:], make([]byte, 100)...)} {
		written, err := whole.Write(part)
		require.NoError(t, err)
		require.Len(t, part, written)
	}
	_, err := cut.Write(sizes[:3])
	require.NoError(t, err)

	second, err := whole.secondNumber()
	_, cutErr := cut.secondNumber()
	_, emptyErr := (&head{}).secondNumber()

	require.NoError(t, err)
	assert.EqualValues(t, file, second)
	assert.Len(t, whole.kept, headLimit)
	require.ErrorIs(t, cutErr, io.ErrUnexpectedEOF)
	assert.ErrorIs(t, emptyErr, io.EOF)
}
