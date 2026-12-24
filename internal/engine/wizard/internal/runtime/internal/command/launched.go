package command

import (
	"path/filepath"
	"slices"
	"strings"
)

const (
	betweenWords    = " \t<>"
	betweenCommands = "\r\n;&|()`"
	unquoted        = 0
)

func Launched(
	line string,
) []string {
	var found []string
	for _, words := range split(line) {
		found = append(found, launchedBy(words)...)
	}
	return found
}

func launchedBy(
	words []word,
) []string {
	at := slices.IndexFunc(words, func(
		w word,
	) bool {
		return !w.isAssignment()
	})
	if at < 0 {
		return nil
	}
	program, rest := expanded(words[at].text), words[at+1:]
	return append([]string{program}, handedOver(nameOf(program), rest)...)
}

func handedOver(
	name string,
	rest []word,
) []string {
	if isShell(name) {
		return Launched(lineFor(name, rest))
	}
	found, isWrapper := wrappers()[name]
	if !isWrapper {
		return nil
	}
	return launchedBy(found.launched(rest))
}

func nameOf(
	program string,
) string {
	name := strings.ToLower(filepath.Base(strings.TrimPrefix(program, "@")))
	return strings.TrimSuffix(name, ".exe")
}

func split(
	line string,
) [][]word {
	s := &splitter{}
	for _, r := range line {
		s.take(r)
	}
	s.endCommand()
	return s.commands
}
