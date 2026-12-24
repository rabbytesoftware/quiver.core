package shelltext

import (
	"strings"
	"unicode"
)

const underscore = '_'

func variableOf(
	name string,
) string {
	end := strings.IndexFunc(name, func(letter rune) bool { return !isInVariable(letter) })
	if end < 0 {
		end = len(name)
	}
	variable, rest := name[:end], name[end:]
	if strings.HasPrefix(rest, ".") || variable == "" || unicode.IsDigit(rune(variable[0])) {
		return ""
	}
	return variable
}

func isInVariable(
	letter rune,
) bool {
	return letter == underscore || letter <= unicode.MaxASCII && (unicode.IsLetter(letter) || unicode.IsDigit(letter))
}
