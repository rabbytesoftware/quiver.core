package recording_test

import (
	"math"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

const half = 10

var everything = recording.Part{To: math.MaxInt64, Lines: 1000, Bytes: 2 * half}

func create(
	t *testing.T,
	folder string,
	run string,
) (recording.Recording, *os.File) {
	t.Helper()
	rec, file, err := recording.Create(folder, run, half)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	return rec, file
}

func write(
	t *testing.T,
	file *os.File,
	text string,
) {
	t.Helper()
	_, err := file.WriteString(text)
	require.NoError(t, err)
}

func last(
	t *testing.T,
	rec recording.Recording,
	part recording.Part,
) recording.Kept {
	t.Helper()
	got, err := rec.Last(part)
	require.NoError(t, err)
	return got
}
