package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func isOpenAfter(
	text string,
) bool {
	a := &arithmetic{}
	for _, r := range text {
		a.take(r)
	}
	return a.isOpen()
}

func TestArithmetic_IsOpenBetweenItsTwoParentheses(
	t *testing.T,
) {
	tests := map[string]bool{
		"":             false,
		"(":            false,
		"( (":          false,
		"$((1":         true,
		"$(((1)+2)":    true,
		"$((1))":       false,
		"$((1)) ; (a":  false,
		"((1)) ; ((2":  true,
		"a ) ) ; ((1+": true,
	}
	for text, want := range tests {
		t.Run(text, func(
			t *testing.T,
		) {
			assert.Equal(t, want, isOpenAfter(text))
		})
	}
}
