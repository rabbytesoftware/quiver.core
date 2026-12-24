package shelltext

import "strings"

const (
	documentOpen = "<<"
	hereString   = "<<<"
	endsWord     = " \t\n;&|<>()"
	quotes       = `'"\`
)

type hereDocument struct {
	until      string
	isQuoted   bool
	isIndented bool
}

func readHereDocument(
	rest string,
) (hereDocument, string) {
	after, isIndented := strings.CutPrefix(strings.TrimPrefix(rest, documentOpen), "-")
	word := strings.TrimLeft(after, " \t")
	start := len(rest) - len(word)
	end := strings.IndexAny(word, endsWord)
	if end >= 0 {
		word = word[:end]
	}
	until := strings.Map(withoutQuotes, word)
	return hereDocument{until: until, isQuoted: until != word, isIndented: isIndented}, rest[:start+len(word)]
}

func withoutQuotes(
	letter rune,
) rune {
	if strings.ContainsRune(quotes, letter) {
		return -1
	}
	return letter
}
