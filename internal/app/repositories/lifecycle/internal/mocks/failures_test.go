package mocks

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFailures_KeepsTheReasons(
	t *testing.T,
) {
	failures := &Failures{Err: assert.AnError}

	err := failures.RecordFailure(t.Context(), "a", assert.AnError)

	assert.Equal(t, assert.AnError, err)
	assert.Equal(t, []error{assert.AnError}, failures.Reasons())
}
