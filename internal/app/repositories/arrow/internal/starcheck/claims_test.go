package starcheck

import (
	"context"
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

func TestClaims_Stop_RefusesNewOnes(
	t *testing.T,
) {
	c := newClaims()

	c.stop(context.Background())

	assert.False(t, c.take("github.com/u/r"))
}

func TestClaims_Stop_LeavesARunningOneWhenTheCallerIsDone(
	t *testing.T,
) {
	c := newClaims()
	c.take("github.com/u/r")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	c.stop(ctx)

	c.release("github.com/u/r")
	assert.False(t, c.take("github.com/u/r"))
}
