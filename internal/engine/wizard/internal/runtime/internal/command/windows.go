//go:build windows

package command

import "golang.org/x/sys/windows/registry"

const (
	quotes = `"`
	escape = '^'

	comment      = -1
	documentRune = -1
)

func expanded(
	word string,
) string {
	found, err := registry.ExpandString(word)
	if err != nil {
		return word
	}
	return found
}
