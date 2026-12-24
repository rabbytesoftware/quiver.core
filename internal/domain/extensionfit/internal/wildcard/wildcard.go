package wildcard

import (
	"regexp"
	"strings"
)

const (
	mark        = "*"
	firstLetter = `[A-Za-z0-9_]`
	nextLetter  = `[A-Za-z0-9_\-+@:=]`
)

func Wildcard(
	text string,
	written string,
	filledIn []string,
) bool {
	literals := strings.Split(text, mark)
	for i, literal := range literals {
		literals[i] = regexp.QuoteMeta(literal)
	}
	fits, err := regexp.Compile(`\A` + strings.Join(literals, piece(filledIn)) + `\z`)
	return err == nil && fits.MatchString(written)
}

func piece(
	filledIn []string,
) string {
	name := nameOf(filledIn)
	first := `(?:` + firstLetter + name + `)`
	next := `(?:\.?(?:` + nextLetter + name + `))*`
	return first + next + `\.?`
}

func nameOf(
	filledIn []string,
) (alternatives string) {
	for _, name := range filledIn {
		alternatives += `|` + regexp.QuoteMeta("${"+name+"}")
	}
	return alternatives
}
