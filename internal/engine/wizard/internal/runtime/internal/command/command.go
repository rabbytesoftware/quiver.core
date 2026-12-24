package command

import (
	"os/exec"
	"path/filepath"
	"strings"
)

func First(
	line string,
) (word string, rest string) {
	line = strings.TrimSpace(line)
	if quoted, isQuoted := strings.CutPrefix(line, `"`); isQuoted {
		word, rest, _ = strings.Cut(quoted, `"`)
		return word, rest
	}
	word, rest, _ = strings.Cut(line, " ")
	return word, rest
}

func Program(
	word string,
) (string, bool) {
	if filepath.Base(word) != word && !filepath.IsAbs(word) {
		return "", false
	}
	found, err := exec.LookPath(word)
	if err != nil {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(found)
	return resolved, err == nil
}
