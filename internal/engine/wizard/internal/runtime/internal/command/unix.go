//go:build darwin || linux

package command

import "os"

const (
	quotes = `"'`
	escape = '\\'

	comment      = '#'
	documentRune = '<'
)

func expanded(
	word string,
) string {
	return os.ExpandEnv(word)
}
