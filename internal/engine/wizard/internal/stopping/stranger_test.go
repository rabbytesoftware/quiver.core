package stopping

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestStranger_Signal_IsRefusedWhileItRuns(
	t *testing.T,
) {
	program := &fakeProgram{isRunning: true}

	assert.ErrorIs(t, stranger{program: program}.Signal(t.Context(), domainstep.SignalKindKill, 0), ErrNotRecognised)
	program.isRunning = false
	assert.NoError(t, stranger{program: program}.Signal(t.Context(), domainstep.SignalKindKill, 0))
	assert.Empty(t, program.signals)
}
