package wizard

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWizard_IsTaken_AnyProgramThatHasTheNumber(
	t *testing.T,
) {
	w := newTestWizard(t)

	assert.True(t, w.IsTaken(os.Getpid()))
	assert.False(t, w.IsTaken(0))
}
