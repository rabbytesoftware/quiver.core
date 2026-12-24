package shelltext

import (
	"strings"
	"unicode"
)

const underscore = '_'

func variablesOf(
	kept []string,
) map[string]string {
	env := make(map[string]string, len(kept))
	for _, name := range kept {
		variable := variableOf(name)
		_, isThere := env[variable]
		if variable == "" || isThere && variable != name {
			continue
		}
		env[variable] = nameOpen + name + nameClose
	}
	return env
}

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
