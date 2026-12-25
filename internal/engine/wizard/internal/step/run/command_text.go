package run

import (
	"maps"
	"strconv"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

const (
	windows = "windows/"
	carrier = "QUIVER_TEXT_"
)

type commandText struct {
	command string
	env     map[string]string
}

func textOf(
	req wizstep.Request,
	s domainstep.RunStep,
) commandText {
	written := s.Command.Resolve(req.OSArch.String())
	req.Vars = without(req.Vars, s.AsWritten)
	if isWindows(req.OSArch) {
		return commandText{command: req.Expand(written)}
	}
	env := make(map[string]string, len(s.AsWritten))
	for i, name := range s.AsWritten {
		variable := variableFor(name, i)
		env[variable] = asWritten(name)
		req.Vars[name] = asWritten(variable)
	}
	return commandText{command: req.Expand(written), env: env}
}

func without(
	vars map[string]string,
	names []string,
) map[string]string {
	left := make(map[string]string, len(vars))
	maps.Copy(left, vars)
	for _, name := range names {
		delete(left, name)
	}
	return left
}

func variableFor(
	name string,
	position int,
) string {
	if isShellName(name) {
		return name
	}
	return carrier + strconv.Itoa(position)
}

func asWritten(
	name string,
) string {
	return "${" + name + "}"
}

func isWindows(
	target domain.OS,
) bool {
	return strings.HasPrefix(target.String(), windows)
}
