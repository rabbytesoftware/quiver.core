//go:build darwin

package browser

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFindDefault_OpenNeverStartsItBelowAnArrow(
	t *testing.T,
) {
	_, isKnown := findDefault()

	assert.False(t, isKnown)
}
