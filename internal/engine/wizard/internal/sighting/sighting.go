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
	return Oldest(found), true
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
	places := make([]string, 0, len(programs))
	for _, program := range programs {
		places = append(places, program.Path)
		places = append(places, placesOf(program.PID)...)
	}
	return slices.ContainsFunc(own, func(
		folder string,
	) bool {
		return isAnyInside(places, folder)
	})
}

func isAnyInside(
	places []string,
	folder string,
) bool {
	return slices.ContainsFunc(places, func(
		place string,
	) bool {
		return place != "" && isInside(folder, straight(place), "")
	})
}

func straight(
	place string,
) string {
	before, rest, goesUp := cutAtUp(filepath.ToSlash(place))
	if !goesUp {
		return filepath.Clean(place)
	}
	parent := filepath.Dir(resolved(straight(before)))
	return straight(parent + "/" + rest)
}

func cutAtUp(
	place string,
) (before, rest string, goesUp bool) {
	elements := strings.Split(place, "/")
	at := slices.Index(elements, "..")
	if at < 1 {
		return place, "", false
	}
	return strings.Join(elements[:at], "/") + "/", strings.Join(elements[at+1:], "/"), true
}

func isInside(
	folder string,
	place string,
	rest string,
) bool {
	if workfs.Inside(folder, filepath.Join(resolved(place), rest)) {
		return true
	}
	parent := filepath.Dir(place)
	return parent != place && isInside(folder, parent, filepath.Join(filepath.Base(place), rest))
}

func resolved(
	place string,
) string {
	found, err := filepath.EvalSymlinks(place)
	if err != nil {
		return place
	}
	return found
}
