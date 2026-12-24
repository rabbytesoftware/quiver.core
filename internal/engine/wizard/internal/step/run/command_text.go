package run

import (
	"maps"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/run/internal/shelltext"
)

const windows = "windows/"

func textOf(
	req wizstep.Request,
	s domainstep.RunStep,
) shelltext.Text {
	written := s.Command.Resolve(req.OSArch.String())
	if len(s.AsWritten) == 0 {
		return shelltext.Text{Command: req.Expand(written)}
	}
	if isWindows(req.OSArch) {
		req.Vars = maps.Clone(req.Vars)
		maps.DeleteFunc(req.Vars, func(name, _ string) bool { return slices.Contains(s.AsWritten, name) })
		return shelltext.Text{Command: req.Expand(written)}
	}
	return shelltext.Fill(written, req.Vars, s.AsWritten)
}

func isWindows(
	os domain.OS,
) bool {
	return strings.HasPrefix(os.String(), windows)
}
