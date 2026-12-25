package step

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestYieldStep(
	t *testing.T,
) {
	only := NewYieldStep()

	assert.Equal(t, StepTypeYield, only.Type())
	assert.Equal(t, "Set the exposed names aside", only.Title())
	assert.True(t, only.ExitOnFailure())
	assert.Equal(t, only, only.Resolve("linux/amd64"))
}
