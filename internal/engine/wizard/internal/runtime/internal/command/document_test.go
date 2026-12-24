package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDocument_EndsWithTheLineOfItsWord(
	t *testing.T,
) {
	tests := map[string]struct {
		word string
		text string
		want bool
	}{
		"its word":              {"END", "firefox\nEND", true},
		"its word on Windows":   {"END", "firefox\nEND\r", true},
		"only a part of a line": {"END", "firefox END", false},
		"behind tabs":           {"-END", "\t\tEND", true},
		"tabs that count":       {"END", "\tEND", false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			d := newDocument(tc.word)
			for _, r := range tc.text {
				d.take(r)
			}

			assert.Equal(t, tc.want, d.endsWith('\n'))
			assert.False(t, d.endsWith('x'))
		})
	}
}
