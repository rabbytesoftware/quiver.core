package sighting

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

func Sighting(
	running []runtime.Program,
	placed []string,
) (runtime.Program, bool) {
	var found []runtime.Program
	for _, path := range placed {
		found = append(found, runningFrom(running, path)...)
	}
	if len(found) == 0 {
		return runtime.Program{}, false
	}
	return slices.MinFunc(found, oldestFirst), true
}

func oldestFirst(
	a runtime.Program,
	b runtime.Program,
) int {
	return cmp.Or(a.StartedAt.Compare(b.StartedAt), cmp.Compare(a.PID, b.PID))
}

func runningFrom(
	running []runtime.Program,
	placed string,
) []runtime.Program {
	info, err := os.Stat(placed)
	resolved, linkErr := filepath.EvalSymlinks(placed)
	if errors.Join(err, linkErr) != nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(running), func(
		program runtime.Program,
	) bool {
		return !isFile(program.Path, filepath.Base(resolved), info)
	})
}

func isFile(
	path string,
	name string,
	info os.FileInfo,
) bool {
	if !strings.EqualFold(filepath.Base(path), name) {
		return false
	}
	other, err := os.Stat(path)
	return err == nil && os.SameFile(info, other)
}
