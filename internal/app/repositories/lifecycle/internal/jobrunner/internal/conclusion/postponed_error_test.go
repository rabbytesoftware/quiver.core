package conclusion

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPostponedError_KeepsItsCause(
	t *testing.T,
) {
	err := &PostponedError{cause: assert.AnError}

	assert.ErrorIs(t, err, assert.AnError)
	assert.ErrorContains(t, err, "not done yet: ")
}
