package naming

import (
	"slices"
	"strings"
	"unicode"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/picker"
)

const marks = " :;,|–—-_.(["

func Name(
	owner string,
	repo string,
	title string,
	products []string,
) string {
	confirming := slices.Concat(products, []string{
		keyOf(owner),
		keyOf(repo),
		keyOf(withoutGenericEnd(owner)),
		keyOf(withoutGenericEnd(repo)),
	})
	for _, candidate := range []string{title, withoutGenericEnd(title)} {
		if !isGeneric(candidate) && slices.Contains(confirming, keyOf(candidate)) {
			return candidate
		}
	}
	if !isGeneric(repo) || isGeneric(owner) {
		return spelled(repo, products)
	}
	return capitalised(owner)
}

func spelled(
	repo string,
	files []string,
) string {
	for _, file := range files {
		if spelling := spellingIn(file, repo); spelling != "" {
			return spelling
		}
	}
	return repo
}

func spellingIn(
	file string,
	repo string,
) string {
	for end, next := range file {
		isName := isSeparator(next) && keyOf(file[:end]) == keyOf(repo)
		addsCapital := repo == strings.ToLower(repo) && file[:end] != strings.ToLower(file[:end])
		if isName && addsCapital {
			return file[:end]
		}
	}
	return ""
}

func isSeparator(
	r rune,
) bool {
	return !unicode.In(r, unicode.L, unicode.M, unicode.N)
}

func keyOf(
	text string,
) string {
	return strings.ToLower(strings.Join(strings.FieldsFunc(text, isSeparator), ""))
}

func isGeneric(
	text string,
) bool {
	return keyOf(withoutGenericEnd(text)) == ""
}

func withoutGenericEnd(
	text string,
) string {
	words := strings.FieldsFunc(text, isSeparator)
	for _, word := range slices.Backward(words) {
		if !isGenericWord(word) {
			return text
		}
		text = strings.TrimRight(text[:strings.LastIndex(text, word)], marks)
	}
	return text
}

func isGenericWord(
	word string,
) bool {
	generic := []string{
		"app", "application", "applications", "apps", "client", "clients", "desktop", "download", "downloads",
		"electron", "frontend", "gui", "installer", "launcher", "mobile", "release", "releases", "shell", "ui", "web",
	}
	return slices.Contains(generic, strings.ToLower(word)) || picker.IsPlatformWord(word)
}

func capitalised(
	owner string,
) string {
	words := strings.FieldsFunc(owner, isSeparator)
	for i, word := range words {
		words[i] = withCapital(word)
	}
	return strings.Join(words, " ")
}

func withCapital(
	word string,
) string {
	if strings.ContainsFunc(word, unicode.IsUpper) {
		return word
	}
	letters := []rune(word)
	letters[0] = unicode.ToUpper(letters[0])
	return string(letters)
}
