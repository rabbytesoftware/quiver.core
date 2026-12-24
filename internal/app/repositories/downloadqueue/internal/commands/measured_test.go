package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMeasured_TakesTheBytesAndLeavesTheRest(
	t *testing.T,
) {
	want := frontJob()
	want.Files, want.Received, want.Total = 2, 40, new(int64(100))

	assert.Equal(t, want, measured(frontJob(), progressOf(40)))
}
