package shelltext

import "strings"

const (
	arithmeticOpen = "(("
	arithmeticEnd  = "))"
)

func isArithmetic(
	text string,
) bool {
	if !strings.HasPrefix(text, arithmeticOpen) {
		return false
	}
	depth := 0
	for i, letter := range text {
		depth += depthOf(letter, '(', ')')
		if depth == 1 && letter == ')' {
			return strings.HasPrefix(text[i:], arithmeticEnd)
		}
	}
	return false
}
