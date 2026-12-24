package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func takeText(
	d *document,
	text string,
) {
	for _, r := range text {
		d.take(r)
	}
}

func TestDocument_EndsWithTheLineOfItsWord(
	t *testing.T,
) {
	tests := map[string]struct {
		isTabbed bool
		text     string
		want     bool
	}{
		"its word":              {false, "firefox\nEND", true},
		"its word on Windows":   {false, "firefox\nEND\r", true},
		"only a part of a line": {false, "firefox END", false},
		"behind tabs":           {true, "\t\tEND", true},
		"tabs that count":       {false, "\tEND", false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			d := &document{end: "END", isTabbed: tc.isTabbed}

			takeText(d, tc.text)

			assert.Equal(t, tc.want, d.endsWith('\n'))
			assert.False(t, d.endsWith('x'))
		})
	}
}
