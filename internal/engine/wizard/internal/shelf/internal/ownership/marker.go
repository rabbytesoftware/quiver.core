package ownership

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/fsguard"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

type Marker struct {
	Owner   string
	Workdir string
}

func (m Marker) Lines(
	bare domain.Namespace,
	workdir string,
	eol string,
) string {
	return m.Owner + string(bare) + eol + m.Workdir + workdir + eol
}

func (m Marker) holder(
	content string,
) Holder {
	owner, _ := markerValue(content, m.Owner)
	workdir, _ := markerValue(content, m.Workdir)
	return Holder{Exists: true, Namespace: domain.Namespace(owner), Target: workdir}
}

func markerValue(
	content string,
	prefix string,
) (string, bool) {
	for _, line := range strings.Split(content, "\n") {
		value, found := strings.CutPrefix(strings.TrimRight(line, "\r"), prefix)
		if found {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

func FileHolder(
	path string,
	marker Marker,
) (Holder, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Holder{}, nil
	}
	if err != nil {
		return Holder{}, fmt.Errorf("inspect %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return Holder{Exists: true}, nil
	}

	data, err := os.ReadFile(path) // #nosec G304 -- path is an entry Quiver is inspecting for its ownership marker
	if err != nil {
		return Holder{}, fmt.Errorf("read %s: %w", path, err)
	}

	return marker.holder(string(data)), nil
}

func ClaimedFiles(
	dir string,
	prefix string,
	suffix string,
	marker Marker,
	claim models.Claim,
) (claimed []string, err error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	failures := []error{}
	for _, e := range entries {
		if !e.Type().IsRegular() || !hasPrefixSuffix(e.Name(), prefix, suffix) {
			continue
		}
		loc := filepath.Join(dir, e.Name())
		h, err := FileHolder(loc, marker)
		failures = append(failures, err)
		if err != nil || !h.ClaimedBy(claim) {
			continue
		}
		claimed = append(claimed, loc)
	}
	return claimed, errors.Join(failures...)
}

func hasPrefixSuffix(
	name string,
	prefix string,
	suffix string,
) bool {
	return len(name) > len(prefix)+len(suffix) && name[:len(prefix)] == prefix && fsguard.HasSuffixFold(name, suffix)
}
