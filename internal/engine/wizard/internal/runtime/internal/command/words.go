package command

import "strings"

const (
	separators = " \t\r\n;&|()<>`"
	unquoted   = 0
)

func Words(
	line string,
) []string {
	var found []string
	for _, word := range split(line) {
		found = append(found, expanded(word))
		found = append(found, nested(word)...)
	}
	return found
}

func nested(
	word string,
) []string {
	if !strings.ContainsAny(word, separators) {
		return nil
	}
	return Words(word)
}

func split(
	line string,
) []string {
	s := &splitter{}
	for _, r := range line {
		s.take(r)
	}
	s.end()
	return s.words
}
