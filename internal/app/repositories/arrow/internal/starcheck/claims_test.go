package starcheck

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClaims_OneHolderPerRepository(
	t *testing.T,
) {
	c := newClaims()

	first := c.take("github.com/u/r")
	second := c.take("github.com/u/r")
	other := c.take("github.com/u/other")
	c.release("github.com/u/r")
	again := c.take("github.com/u/r")

	assert.Equal(t, []bool{true, false, true, true}, []bool{first, second, other, again})
}
