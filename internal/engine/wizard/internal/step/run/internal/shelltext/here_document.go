package shelltext

import "strings"

const (
	documentOpen = "<<"
	hereString   = "<<<"
	endsWord     = " \t\n;&|<>()"
	quotes       = `'"\`
	pairedQuotes = `'"`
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
	word = word[:wordEnd(word)]
	until := strings.Map(withoutQuotes, word)
	return hereDocument{until: until, isQuoted: until != word, isIndented: isIndented}, rest[:start+len(word)]
}

func wordEnd(
	text string,
) int {
	var quote rune
	for i, letter := range text {
		if quote == 0 && strings.ContainsRune(endsWord, letter) {
			return i
		}
		quote = quoteAfter(quote, letter)
	}
	return len(text)
}

func quoteAfter(
	quote rune,
	letter rune,
) rune {
	if letter == quote {
		return 0
	}
	if quote == 0 && strings.ContainsRune(pairedQuotes, letter) {
		return letter
	}
	return quote
}

func withoutQuotes(
	letter rune,
) rune {
	if strings.ContainsRune(quotes, letter) {
		return -1
	}
	return letter
}
