package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func takeAll(
	s *splitter,
	line string,
) {
	for _, r := range line {
		s.take(r)
	}
	s.endCommand()
}

func TestSplitter_Take_JoinsWhatIsQuoted(
	t *testing.T,
) {
	tests := map[string][][]word{
		"":                 nil,
		" ; ":              nil,
		`one "two three"`:  {{{text: "one"}, {text: "two three", isQuoted: true}}},
		`o"n"e`:            {{{text: "one", isQuoted: true}}},
		"one&&two > three": {{{text: "one"}}, {{text: "two"}, {text: "three"}}},
		`a "" b`:           {{{text: "a"}, {isQuoted: true}, {text: "b"}}},
	}
	for line, want := range tests {
		t.Run(line, func(
			t *testing.T,
		) {
			s := &splitter{}

			takeAll(s, line)

			assert.Equal(t, want, s.commands)
		})
	}
}
