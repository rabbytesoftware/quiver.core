package download

import (
	"slices"
	"strings"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

const unresolvedReference = "${"

type aheadFile struct {
	held         heldFile
	destinations []string
	timeout      time.Duration
	required     bool
}

func filesAhead(
	req wizstep.Request,
	steps []domainstep.Step,
) []aheadFile {
	var files []aheadFile
	for _, s := range steps {
		files = withFileOf(files, req, s)
	}
	return files
}

func withFileOf(
	files []aheadFile,
	req wizstep.Request,
	s domainstep.Step,
) []aheadFile {
	file, ok := aheadFileOf(req, s)
	if !ok {
		return files
	}
	same := slices.IndexFunc(files, func(other aheadFile) bool { return other.held == file.held })
	if same < 0 {
		return append(files, file)
	}
	files[same].required = files[same].required || file.required
	files[same].destinations = append(files[same].destinations, file.destinations...)
	return files
}

func aheadFileOf(
	req wizstep.Request,
	s domainstep.Step,
) (aheadFile, bool) {
	fetch, ok := s.(domainstep.FetchStep)
	if !ok {
		return aheadFile{}, false
	}
	source := sourceOf(req, fetch)
	if !source.known() || requireHTTP(source.url) != nil {
		return aheadFile{}, false
	}
	timeout, err := timeoutOf(req, fetch)
	if err != nil {
		return aheadFile{}, false
	}
	return aheadFile{
		held:         source.heldIn(req.Holding),
		destinations: []string{req.ResolvePath(fetch.To.Resolve(req.OSArch.String()))},
		timeout:      timeout,
		required:     fetch.ExitOnFailure(),
	}, true
}

func timeoutOf(
	req wizstep.Request,
	s domainstep.FetchStep,
) (time.Duration, error) {
	declared := s.Timeout.Resolve(req.OSArch.String())
	if declared == "" {
		return 0, nil
	}
	return time.ParseDuration(declared)
}

func isUnresolved(
	value string,
) bool {
	return strings.Contains(value, unresolvedReference)
}
