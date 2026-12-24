package command

import "strings"

type splitter struct {
	commands  [][]string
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
	case s.quote == unquoted && strings.ContainsRune(betweenWords, r):
		s.endWord()
	case s.quote == unquoted && strings.ContainsRune(betweenCommands, r):
		s.endCommand()
	case s.quote == r:
		s.quote = unquoted
	default:
		s.word.WriteRune(r)
	}
}

func (s *splitter) endWord() {
	if s.word.Len() > 0 {
		s.words = append(s.words, s.word.String())
	}
	s.word.Reset()
}

func (s *splitter) endCommand() {
	s.endWord()
	if len(s.words) > 0 {
		s.commands = append(s.commands, s.words)
	}
	s.words = nil
}
