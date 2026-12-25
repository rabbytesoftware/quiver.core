package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetOutput_NoUserFile_KeepsTenMebibytes(
	t *testing.T,
) {
	t.Setenv("QUIVER_HOME", t.TempDir())
	resetForTesting()
	t.Cleanup(resetForTesting)

	assert.Equal(t, Output{MaxBytes: 10485760}, GetOutput())
}
