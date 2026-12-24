package later

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHoldsTurn(
	t *testing.T,
) {
	assert.False(t, HoldsTurn(t.Context()))
	assert.True(t, HoldsTurn(withTurn(t.Context())))
}
