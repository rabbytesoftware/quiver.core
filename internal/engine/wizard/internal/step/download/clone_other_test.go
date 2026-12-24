//go:build !darwin

package download

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClone_IsNotOfferedHere(
	t *testing.T,
) {
	assert.ErrorIs(t, clone("from", "to"), errors.ErrUnsupported)
}
