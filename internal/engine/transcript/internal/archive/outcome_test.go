package archive

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOutcome_And_KeepsWhatWorkedAndWhatFailed(
	t *testing.T,
) {
	refused := errors.New("refused")

	both := outcome{hasWorked: true}.and(outcome{err: refused})

	assert.True(t, both.hasWorked)
	assert.ErrorIs(t, both.err, refused)
	assert.Equal(t, outcome{}, outcome{}.and(outcome{}))
}
