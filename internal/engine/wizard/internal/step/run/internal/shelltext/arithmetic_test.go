package shelltext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsArithmetic(
	t *testing.T,
) {
	testCases := []struct {
		name string
		text string
		want bool
	}{
		{"a shift", "((1<<2)) x", true},
		{"brackets inside", "((1<<(1+1)))", true},
		{"two commands in brackets", "((a); b)", false},
		{"one bracket", "(a)", false},
		{"no end", "((a", false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, isArithmetic(tc.text))
		})
	}
}
