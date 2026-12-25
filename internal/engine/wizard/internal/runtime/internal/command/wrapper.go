package command

import (
	"slices"
	"strings"
)

const (
	endOfOptions = "--"
	shortOption  = 2
	alone        = 1
	withValue    = 2
	itsDuration  = 1
)

type wrapper struct {
	verb     string
	sign     string
	valued   []string
	asks     []string
	between  int
	hasTitle bool

	ignoresCase bool
}

func wrappers() map[string]wrapper {
	plain := wrapper{sign: "-"}
	return map[string]wrapper{
		"!": plain, "{": plain, "if": plain, "then": plain, "elif": plain, "else": plain,
		"while": plain, "until": plain, "do": plain, "time": plain,
		"call": plain, "nohup": plain, "setsid": plain, "dbus-run-session": plain, "dbus-launch": plain,
		"command":       {sign: "-", asks: []string{"-v", "-V"}},
		"exec":          {sign: "-", valued: []string{"-a"}},
		"env":           {sign: "-", valued: []string{"-u", "--unset", "-C", "--chdir"}},
		"nice":          {sign: "-", valued: []string{"-n", "--adjustment"}},
		"ionice":        {sign: "-", valued: []string{"-c", "--class", "-n", "--classdata"}},
		"stdbuf":        {sign: "-", valued: []string{"-i", "-o", "-e"}},
		"timeout":       {sign: "-", valued: []string{"-s", "--signal", "-k", "--kill-after"}, between: itsDuration},
		"sudo":          {sign: "-", valued: []string{"-u", "--user", "-g", "--group", "-D", "--chdir"}, asks: []string{"-l", "--list"}},
		"systemd-run":   {sign: "-", valued: []string{"-u", "--unit", "-p", "--property", "-E", "--setenv"}},
		"xvfb-run":      {sign: "-", valued: []string{"-n", "--server-num", "-s", "--server-args", "-e", "--error-file"}},
		"flatpak":       {sign: "-", verb: "run"},
		"snap":          {sign: "-", verb: "run"},
		"start-process": {sign: "-", valued: []string{"-ArgumentList", "-WorkingDirectory", "-WindowStyle", "-Verb"}, ignoresCase: true},
		"start":         {sign: "/", valued: []string{"/d", "/node", "/affinity"}, hasTitle: true, ignoresCase: true},
	}
}

func (w wrapper) launched(
	rest []word,
) []word {
	if w.verb != "" {
		return w.afterVerb(rest)
	}
	if w.hasTitle && len(rest) > 0 && rest[0].isQuoted {
		rest = rest[1:]
	}
	for len(rest) > 0 && strings.HasPrefix(rest[0].text, w.sign) {
		option := rest[0].text
		if slices.Contains(w.asks, option) {
			return nil
		}
		rest = rest[min(w.lengthOf(option), len(rest)):]
		if option == endOfOptions {
			break
		}
	}
	return rest[min(w.between, len(rest)):]
}

func (w wrapper) afterVerb(
	rest []word,
) []word {
	at := slices.IndexFunc(rest, func(
		candidate word,
	) bool {
		return !strings.HasPrefix(candidate.text, w.sign)
	})
	if at < 0 || rest[at].text != w.verb {
		return nil
	}
	return wrapper{sign: w.sign}.launched(rest[at+1:])
}

func (w wrapper) lengthOf(
	option string,
) int {
	isCluster := w.sign == "-" && len(option) > shortOption && !strings.HasPrefix(option, endOfOptions)
	if w.isValued(option) || (isCluster && w.endsWithValued(option)) {
		return withValue
	}
	return alone
}

func (w wrapper) isValued(
	option string,
) bool {
	return slices.ContainsFunc(w.valued, func(
		valued string,
	) bool {
		return option == valued || (w.ignoresCase && strings.EqualFold(option, valued))
	})
}

func (w wrapper) endsWithValued(
	cluster string,
) bool {
	at := strings.IndexFunc(cluster[1:], func(
		letter rune,
	) bool {
		return slices.Contains(w.valued, "-"+string(letter))
	})
	return at == len(cluster)-shortOption
}
