package step

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRegainStep(
	t *testing.T,
) {
	only := NewRegainStep([]string{"/apps/app"})

	assert.Equal(t, StepTypeRegain, only.Type())
	assert.Equal(t, "Take the exposed names back", only.Title())
	assert.True(t, only.ExitOnFailure())
	assert.Equal(t, only, only.Resolve("linux/amd64"))
	assert.Equal(t, []string{"/apps/app"}, only.From)
}
