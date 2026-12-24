package retarget

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGrip_TakesTheNamesOfAJobOnce(
	t *testing.T,
) {
	names := &takenNames{}
	held := newGrip(names)

	require.NoError(t, held.take(t.Context(), switchJob()))
	names.err = assert.AnError
	require.NoError(t, held.take(t.Context(), switchJob()))
	assert.True(t, names.IsTaken(stable))
	assert.True(t, names.IsTaken(nightly))

	held.release(jobID)
	held.release(jobID)

	assert.True(t, names.areFree())
	assert.ErrorIs(t, held.take(t.Context(), switchJob()), assert.AnError)
}
