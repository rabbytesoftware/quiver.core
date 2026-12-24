package later

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHoldsTurn(
	t *testing.T,
) {
	assert.False(t, HoldsTurn(t.Context()))
	assert.True(t, HoldsTurn(withTurn(t.Context(), &turn{})))
	assert.False(t, HoldsTurn(WithoutTurn(withTurn(t.Context(), &turn{}))))
}

func TestNoteWrite(
	t *testing.T,
) {
	own := &turn{}
	ctx := withTurn(t.Context(), own)

	NoteWrite(t.Context())
	NoteWrite(WithoutTurn(ctx))
	assert.False(t, own.hasWritten.Load())
	NoteWrite(ctx)
	assert.True(t, own.hasWritten.Load())
}
