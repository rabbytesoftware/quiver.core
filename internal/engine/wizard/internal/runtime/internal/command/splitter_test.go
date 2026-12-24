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

func TestSplitter_Take_JoinsWhatIsQuotedAndLeavesOutWhatIsEmpty(
	t *testing.T,
) {
	tests := map[string][][]string{
		"":                 nil,
		" ; ":              nil,
		`one "two three"`:  {{"one", "two three"}},
		`o"n"e`:            {{"one"}},
		"one&&two > three": {{"one"}, {"two", "three"}},
		`a "" b`:           {{"a", "b"}},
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
