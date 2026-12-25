package naming

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSettle(
	t *testing.T,
) {
	only := Settle{}

	assert.Equal(t, StepTypeSettle, only.Type())
	assert.Equal(t, "Settle the exposed names", only.Title())
	assert.True(t, only.ExitOnFailure())
	assert.Equal(t, only, only.Resolve("linux/amd64"))
}
