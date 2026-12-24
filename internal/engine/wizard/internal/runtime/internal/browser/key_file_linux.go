//go:build linux

package browser

import (
	"os"
	"path/filepath"
	"strings"
)

func readKeyFile(
	path string,
	part string,
) map[string]string {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil
	}

	values := map[string]string{}
	for _, line := range linesOf(string(raw), part) {
		note(values, line)
	}
	return values
}

func linesOf(
	text string,
	part string,
) []string {
	_, text, _ = strings.Cut("\n"+text, "\n["+part+"]")
	text, _, _ = strings.Cut(text, "\n[")
	return strings.Split(text, "\n")
}

func note(
	values map[string]string,
	line string,
) {
	key, value, isPair := strings.Cut(line, "=")
	key = strings.TrimSpace(key)
	if _, isNoted := values[key]; !isPair || isNoted {
		return
	}
	values[key] = strings.TrimSpace(value)
}
