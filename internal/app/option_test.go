package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveOpts(
	t *testing.T,
) {
	got := resolveOpts([]Option{WithStartedBy("someone")})

	assert.Equal(t, appOpts{startedBy: "someone"}, got)
}
