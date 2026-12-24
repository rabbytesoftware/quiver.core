package sighting

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

func Belongs(
	programs []runtime.Entry,
	folder string,
	own []string,
) bool {
	return isInside(folder, own) || slices.ContainsFunc(programs, func(
		program runtime.Entry,
	) bool {
		return isInside(program.Path, own)
	})
}

func isInside(
	path string,
	own []string,
) bool {
	return path != "" && slices.ContainsFunc(own, func(
		folder string,
	) bool {
		return folder == path || workfs.Inside(folder, path)
	})
}
