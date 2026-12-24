package sighting

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

func Sighting(
	running []runtime.Entry,
	placed []string,
) (runtime.Entry, bool) {
	var found []runtime.Entry
	for _, path := range placed {
		found = append(found, runningFrom(running, path)...)
	}
	if len(found) == 0 {
		return runtime.Entry{}, false
	}
	return slices.MinFunc(found, oldestFirst), true
}

func oldestFirst(
	a runtime.Entry,
	b runtime.Entry,
) int {
	return cmp.Or(a.StartedAt.Compare(b.StartedAt), cmp.Compare(a.PID, b.PID))
}

func runningFrom(
	running []runtime.Entry,
	placed string,
) []runtime.Entry {
	info, err := os.Stat(placed)
	resolved, linkErr := filepath.EvalSymlinks(placed)
	if errors.Join(err, linkErr) != nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(running), func(
		program runtime.Entry,
	) bool {
		return !isFile(program.Path, filepath.Base(resolved), info)
	})
}

func IsFrom(
	program runtime.Entry,
	placed []string,
) bool {
	return slices.ContainsFunc(placed, func(
		path string,
	) bool {
		return len(runningFrom([]runtime.Entry{program}, path)) > 0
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

func Belongs(
	programs []runtime.Entry,
	placesOf func(
		pid int,
	) []string,
	own []string,
) bool {
	return slices.ContainsFunc(programs, func(
		program runtime.Entry,
	) bool {
		places := append(placesOf(program.PID), program.Path)
		return slices.ContainsFunc(places, isInside(own))
	})
}

func isInside(
	own []string,
) func(
	path string,
) bool {
	return func(
		path string,
	) bool {
		return path != "" && slices.ContainsFunc(own, func(
			folder string,
		) bool {
			return workfs.Inside(folder, path)
		})
	}
}
