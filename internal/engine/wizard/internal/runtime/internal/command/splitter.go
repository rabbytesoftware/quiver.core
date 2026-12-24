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
	isComment bool
	signs     string
	sum       arithmetic
	awaited   *document
	documents []*document
	isInside  bool
}

func (s *splitter) take(
	r rune,
) {
	if s.isInside {
		s.takeOfDocument(r)
		return
	}
	isPlain := s.quote == unquoted && !s.isLiteral
	isTabSign := s.signs == documentSign && r == tabbedSign
	if isPlain {
		s.noteSigns(r)
	}
	if s.isComment || isTabSign {
		return
	}
	s.takeOfCommand(r)
	if isPlain && r == '\n' {
		s.isInside = len(s.documents) > 0
	}
}

func (s *splitter) takeOfDocument(
	r rune,
) {
	if !s.documents[0].endsWith(r) {
		s.documents[0].take(r)
		return
	}
	s.documents = s.documents[1:]
	s.isInside = len(s.documents) > 0
}

func (s *splitter) noteSigns(
	r rune,
) {
	isBeginning := s.text.Len() == 0 && !s.isQuoted
	s.isComment = (s.isComment && r != '\n') || (r == comment && isBeginning)
	if s.isComment {
		return
	}
	s.sum.take(r)
	if r == documentRune && !s.sum.isOpen() {
		s.endWord()
		s.signs += string(r)
		return
	}
	if s.signs == documentSign {
		s.awaited = &document{isTabbed: r == tabbedSign}
	}
	s.signs = ""
}

func (s *splitter) takeOfCommand(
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
	isWord := s.text.Len() > 0 || s.isQuoted
	isEndOfDocument := isWord && s.awaited != nil
	if isEndOfDocument {
		s.awaited.end = s.text.String()
		s.documents, s.awaited = append(s.documents, s.awaited), nil
	}
	if isWord && !isEndOfDocument {
		s.words = append(s.words, word{text: s.text.String(), isQuoted: s.isQuoted, isNameRaw: s.isNameRaw})
	}
	s.text.Reset()
	s.isQuoted, s.isNameRaw = false, false
}

func (s *splitter) endCommand() {
	s.endWord()
	s.signs, s.awaited = "", nil
	if len(s.words) > 0 {
		s.commands = append(s.commands, s.words)
	}
	s.words = nil
}
