package naming

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestYield(
	t *testing.T,
) {
	only := Yield{}

	assert.Equal(t, StepTypeYield, only.Type())
	assert.Equal(t, "Set the exposed names aside", only.Title())
	assert.True(t, only.ExitOnFailure())
	assert.Equal(t, only, only.Resolve("linux/amd64"))
}
