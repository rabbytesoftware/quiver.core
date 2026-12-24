package later

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRow_KeepsItsWorkUntilItIsTaken(
	t *testing.T,
) {
	second, done := errors.New("second"), []string{}
	r := newRow()
	require.NoError(t, r.cause())
	r.add(assert.AnError, func(context.Context) { done = append(done, "first") })
	r.add(second, func(context.Context) { done = append(done, "second") })
	require.ErrorIs(t, r.cause(), assert.AnError)
	require.ErrorIs(t, r.cause(), second)

	for _, again := range r.take() {
		again(t.Context())
	}

	assert.Equal(t, []string{"first", "second"}, done)
	require.NoError(t, r.cause())
	assert.Empty(t, r.take())
}
