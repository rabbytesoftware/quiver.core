package command

import "strings"

type splitter struct {
	commands  [][]word
	words     []word
	text      strings.Builder
	quote     rune
	isQuoted  bool
	isNameRaw bool
	isLiteral bool
}

func (s *splitter) take(
	r rune,
) {
	switch {
	case s.isLiteral:
		s.takeLiteral(r)
	case s.quote == unquoted && r == escape:
		s.isLiteral = true
	case s.quote == unquoted && strings.ContainsRune(quotes, r):
		s.open(r)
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

func (s *splitter) takeLiteral(
	r rune,
) {
	s.isLiteral = r == '\r'
	if !strings.ContainsRune("\r\n", r) {
		s.text.WriteRune(r)
	}
}

func (s *splitter) open(
	quote rune,
) {
	if !s.isQuoted {
		s.isNameRaw = strings.Contains(s.text.String(), "=")
	}
	s.quote, s.isQuoted = quote, true
}

func (s *splitter) endWord() {
	if s.text.Len() > 0 || s.isQuoted {
		s.words = append(s.words, word{text: s.text.String(), isQuoted: s.isQuoted, isNameRaw: s.isNameRaw})
	}
	s.text.Reset()
	s.isQuoted, s.isNameRaw = false, false
}

func (s *splitter) endCommand() {
	s.endWord()
	if len(s.words) > 0 {
		s.commands = append(s.commands, s.words)
	}
	s.words = nil
}
