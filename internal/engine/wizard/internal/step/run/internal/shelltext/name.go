package shelltext

import "strings"

const (
	nameOpen  = "${"
	nameClose = "}"
)

func nameAtStart(
	text string,
) (string, bool) {
	body, isOpen := strings.CutPrefix(text, nameOpen)
	if !isOpen {
		return "", false
	}
	end := closingBrace(body)
	if end < 0 {
		end = strings.Index(body, nameClose)
	}
	if end < 0 {
		return "", false
	}
	return body[:end], true
}

func closingBrace(
	body string,
) int {
	depth := 1
	for i, letter := range body {
		depth += depthOf(letter, '{', '}')
		if depth == 0 {
			return i
		}
	}
	return -1
}

func depthOf(
	letter rune,
	opening rune,
	closing rune,
) int {
	switch letter {
	case opening:
		return 1
	case closing:
		return -1
	default:
		return 0
	}
}

func asWritten(
	name string,
) string {
	return nameOpen + name + nameClose
}
