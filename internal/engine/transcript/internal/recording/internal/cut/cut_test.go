package cut_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording/internal/cut"
)

func TestCut_TextBeginsWhereItCanBeRead(
	t *testing.T,
) {
	tests := map[string]struct {
		text string
		at   int
		want string
	}{
		"nothing is cut off":                   {"one\ntwo\n", 0, "one\ntwo\n"},
		"inside a line":                        {"one\ntwo\nthree", 5, "three"},
		"at the start of a line":               {"one\ntwo\n", 4, "two\n"},
		"a line drawn over and over":           {"10%\r20%\r30%", 5, "30%"},
		"one long line":                        {"0123456789", 4, "456789"},
		"one long line with its end":           {"0123456789\n", 4, "456789\n"},
		"inside a letter":                      {"aé€b", 4, "b"},
		"inside a colour":                      {"\x1b[1;31mred", 4, "red"},
		"right after a colour":                 {"\x1b[31mred", 5, "red"},
		"inside a colour that never ends":      {"a\x1b[31", 4, ""},
		"after a lone escape":                  {"a\x1bbcd", 3, "cd"},
		"an escape is the last thing before":   {"a\x1b", 2, ""},
		"bytes that aren't text keep the rest": {"\x80\x80\x80\x80\x80\x80\x80", 1, "\x80\x80"},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, tc.text[cut.Cut([]byte(tc.text), tc.at):])
		})
	}
}
