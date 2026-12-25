package archive

import (
	"fmt"
	"io/fs"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLostError_IsNoRunAndSaysWhy(
	t *testing.T,
) {
	cause := fmt.Errorf("archive: folder: %w", &fs.PathError{Op: "mkdir", Path: "one", Err: syscall.ENOSPC})

	err := &LostError{run: "one", cause: cause}

	require.ErrorIs(t, err, ErrNoRun)
	assert.Equal(t, syscall.ENOSPC, err.Reason())
	assert.EqualError(t, err, "archive: the output of run one was lost: "+cause.Error())
}
