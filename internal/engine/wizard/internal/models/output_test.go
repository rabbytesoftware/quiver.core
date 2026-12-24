package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOutput_End_IsWhereTheTextEnds(
	t *testing.T,
) {
	kept := Output{Position: func() int64 { return 12 }}

	assert.Equal(t, int64(12), kept.End())
	assert.Zero(t, Output{}.End())
}
