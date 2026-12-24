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
	flagSign        = "--"
)

func Launched(
	line string,
) []string {
	var found []string
	for _, word := range slices.Concat(launching(split(line))...) {
		found = append(found, expanded(word))
		found = append(found, nested(word)...)
	}
	return found
}

func launching(
	commands [][]string,
) [][]string {
	found := make([][]string, 0, len(commands))
	for _, words := range commands {
		found = append(found, withoutFlags(untilNothingIsLaunched(words)))
	}
	return found
}

func untilNothingIsLaunched(
	words []string,
) []string {
	at := slices.IndexFunc(words, launchesNothing)
	if at < 0 {
		return words
	}
	return words[:at]
}

func launchesNothing(
	word string,
) bool {
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(word)), ".exe")
	return slices.Contains([]string{"cd", "pkill", "killall", "taskkill"}, name)
}

func withoutFlags(
	words []string,
) []string {
	found := make([]string, 0, len(words))
	for at, word := range words {
		isValue := at > 0 && takesTheNext(words[at-1])
		if isFlag(word) || isValue {
			continue
		}
		found = append(found, word)
	}
	return found
}

func isFlag(
	word string,
) bool {
	return strings.HasPrefix(word, flagSign)
}

func takesTheNext(
	word string,
) bool {
	return isFlag(word) && word != flagSign && !strings.Contains(word, "=")
}

func nested(
	word string,
) []string {
	if !strings.ContainsAny(word, betweenWords+betweenCommands) {
		return nil
	}
	return Launched(word)
}

func split(
	line string,
) [][]string {
	s := &splitter{}
	for _, r := range line {
		s.take(r)
	}
	s.endCommand()
	return s.commands
}
