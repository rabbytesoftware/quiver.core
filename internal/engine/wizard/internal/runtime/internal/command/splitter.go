package command

import "strings"

type splitter struct {
	commands  [][]word
	words     []word
	text      strings.Builder
	quote     rune
	isQuoted  bool
	isLiteral bool
}

func (s *splitter) take(
	r rune,
) {
	switch {
	case s.isLiteral:
		s.isLiteral = false
		s.text.WriteRune(r)
	case s.quote == unquoted && r == escape:
		s.isLiteral = true
	case s.quote == unquoted && strings.ContainsRune(quotes, r):
		s.quote, s.isQuoted = r, true
	case s.quote == unquoted && strings.ContainsRune(betweenWords, r):
		s.endWord()
	case s.quote == unquoted && strings.ContainsRune(betweenCommands, r):
		s.endCommand()
	case s.quote == r:
		s.quote = unquoted
	default:
		s.text.WriteRune(r)
	}
}

func (s *splitter) endWord() {
	if s.text.Len() > 0 || s.isQuoted {
		s.words = append(s.words, word{text: s.text.String(), isQuoted: s.isQuoted})
	}
	s.text.Reset()
	s.isQuoted = false
}

func (s *splitter) endCommand() {
	s.endWord()
	if len(s.words) > 0 {
		s.commands = append(s.commands, s.words)
	}
	s.words = nil
}
