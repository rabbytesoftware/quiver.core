package strategies

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReportedFile_Write(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "file")
	file, err := os.Create(path)
	require.NoError(t, err)
	_, watch := watchIdle(t.Context(), time.Minute, (&keptTimer{}).after)
	defer watch.stop()
	total := int64(12)
	var received []int64
	written := &reportedFile{
		file: file, received: 4, total: &total, watch: watch, speed: newSpeedFloor(1, time.Minute, time.Now),
		report: func(count int64, whole *int64) {
			assert.Equal(t, &total, whole)
			received = append(received, count)
		},
	}

	for _, chunk := range []string{"half", "full"} {
		count, err := written.Write([]byte(chunk))
		require.NoError(t, err)
		assert.Equal(t, len(chunk), count)
	}
	require.NoError(t, file.Close())
	_, err = written.Write([]byte("late"))

	require.ErrorIs(t, err, fs.ErrClosed)
	assert.Equal(t, []int64{8, 12, 12}, received)
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "halffull", string(content))
}
