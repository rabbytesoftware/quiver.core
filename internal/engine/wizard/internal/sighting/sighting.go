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

const replaced = " (deleted)"

func Sighting(
	running []runtime.Entry,
	placed []string,
	former []string,
) (runtime.Entry, bool) {
	found := Inside(running, former)
	for _, path := range placed {
		found = append(found, runningFrom(running, path)...)
	}
	if len(found) == 0 {
		return runtime.Entry{}, false
	}
	return Oldest(found), true
}

func Inside(
	running []runtime.Entry,
	places []string,
) []runtime.Entry {
	places = workfs.AllResolved(places)
	return slices.DeleteFunc(slices.Clone(running), func(
		program runtime.Entry,
	) bool {
		return !isInAny(program.Path, places) && !isInAny(startedAs(program.Path), places)
	})
}

func isInAny(
	path string,
	places []string,
) bool {
	return slices.ContainsFunc(places, func(
		place string,
	) bool {
		return workfs.Inside(place, path)
	})
}

func startedAs(
	path string,
) string {
	if _, err := os.Lstat(path); err == nil {
		return workfs.BeforeAside(path)
	}
	return workfs.BeforeAside(strings.TrimSuffix(path, replaced))
}

func Oldest(
	programs []runtime.Entry,
) runtime.Entry {
	return slices.MinFunc(programs, oldestFirst)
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
		return !isFile(startedAs(program.Path), filepath.Base(resolved), info)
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
