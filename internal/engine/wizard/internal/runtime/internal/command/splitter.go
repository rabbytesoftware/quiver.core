package command

import "strings"

type splitter struct {
	words     []string
	word      strings.Builder
	quote     rune
	isLiteral bool
}

func (s *splitter) take(
	r rune,
) {
	switch {
	case s.isLiteral:
		s.isLiteral = false
		s.word.WriteRune(r)
	case s.quote == unquoted && r == escape:
		s.isLiteral = true
	case s.quote == unquoted && strings.ContainsRune(quotes, r):
		s.quote = r
	case s.quote == unquoted && strings.ContainsRune(separators, r):
		s.end()
	case s.quote == r:
		s.quote = unquoted
	default:
		s.word.WriteRune(r)
	}
}

func (s *splitter) end() {
	if s.word.Len() > 0 {
		s.words = append(s.words, s.word.String())
	}
	s.word.Reset()
}

func isLine(
	word string,
) bool {
	return strings.ContainsAny(word, separators)
}
