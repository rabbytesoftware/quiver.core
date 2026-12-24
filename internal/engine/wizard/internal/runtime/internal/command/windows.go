//go:build windows

package command

import "golang.org/x/sys/windows/registry"

const (
	quotes = `"`
	escape = '^'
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
