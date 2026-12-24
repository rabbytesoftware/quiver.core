//go:build darwin || linux

package command

import "os"

const (
	quotes = `"'`
	escape = '\\'
)

func expanded(
	word string,
) string {
	return os.ExpandEnv(word)
}
