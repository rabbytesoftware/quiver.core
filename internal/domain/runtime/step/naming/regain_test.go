package naming

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRegain(
	t *testing.T,
) {
	only := Regain{From: []string{"/apps/app"}}

	assert.Equal(t, StepTypeRegain, only.Type())
	assert.Equal(t, "Take the exposed names back", only.Title())
	assert.True(t, only.ExitOnFailure())
	assert.Equal(t, only, only.Resolve("linux/amd64"))
}
