package command

import (
	"slices"
	"strings"
)

const (
	evaluated    = "eval"
	windowsShell = "cmd"
	powerShell   = "powershell"
	namedOption  = "-o"
)

func isShell(
	name string,
) bool {
	return slices.Contains([]string{"sh", "bash", "dash", "zsh", "ksh", "fish", windowsShell, evaluated, powerShell, "pwsh"}, name)
}

func lineFor(
	name string,
	rest []word,
) string {
	switch name {
	case evaluated:
		return joined(rest)
	case windowsShell:
		return joined(afterOption(rest, "/", isForCmd))
	case powerShell, "pwsh":
		return joined(ownOfPowerShell().launched(rest))
	default:
		after := afterOption(rest, "-", isForShell)
		return joined(after[:min(1, len(after))])
	}
}

func ownOfPowerShell() wrapper {
	return wrapper{
		sign:        "-",
		ignoresCase: true,
		valued: []string{
			"-ExecutionPolicy", "-Exec", "-ex", "-ep", "-WindowStyle", "-w", "-Version", "-v",
			"-InputFormat", "-if", "-OutputFormat", "-of", "-ConfigurationName", "-WorkingDirectory", "-wd",
		},
	}
}

func afterOption(
	rest []word,
	sign string,
	isLineNext func(
		option string,
	) bool,
) []word {
	for at, w := range rest {
		isValue := at > 0 && rest[at-1].text == namedOption
		if !isValue && !strings.HasPrefix(w.text, sign) {
			return nil
		}
		if isLineNext(w.text) {
			return rest[at+1:]
		}
	}
	return nil
}

func isForCmd(
	option string,
) bool {
	return slices.Contains([]string{"/c", "/k"}, strings.ToLower(option))
}

func isForShell(
	option string,
) bool {
	flags, isOption := strings.CutPrefix(option, "-")
	return isOption && !strings.HasPrefix(flags, "-") && strings.HasSuffix(flags, "c")
}

func joined(
	words []word,
) string {
	if len(words) == 1 {
		return words[0].text
	}
	written := make([]string, 0, len(words))
	for _, w := range words {
		written = append(written, w.asWritten())
	}
	return strings.Join(written, " ")
}
