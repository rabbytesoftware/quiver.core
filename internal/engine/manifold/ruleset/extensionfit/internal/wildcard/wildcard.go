package wildcard

import (
	"regexp"
	"strings"
)

func Fits(
	text string,
	written string,
	filledIn []string,
) bool {
	literals := strings.Split(text, "*")
	for i, literal := range literals {
		literals[i] = regexp.QuoteMeta(literal)
	}
	fits, err := regexp.Compile(`\A` + strings.Join(literals, piece(filledIn)) + `\z`)
	return err == nil && fits.MatchString(written)
}

func piece(
	filledIn []string,
) string {
	var names strings.Builder
	for _, name := range filledIn {
		names.WriteString("|" + regexp.QuoteMeta("${"+name+"}"))
	}
	first := `(?:[A-Za-z0-9_]` + names.String() + `)`
	next := `(?:\.?(?:[A-Za-z0-9_\-+@:=]` + names.String() + `))*`
	return first + next + `\.?`
}
