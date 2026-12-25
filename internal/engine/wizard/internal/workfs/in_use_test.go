package workfs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExplained_AnotherReason_StaysAsItIs(
	t *testing.T,
) {
	assert.Equal(t, assert.AnError, Explained(assert.AnError))
	assert.NoError(t, Explained(nil))
}
