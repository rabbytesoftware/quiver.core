package moving

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAbandonedError_NamesItsCause(
	t *testing.T,
) {
	err := &AbandonedError{cause: assert.AnError}

	assert.EqualError(t, err, "given up: "+assert.AnError.Error())
	assert.ErrorIs(t, err, assert.AnError)
	assert.True(t, err.IsLasting())
}
