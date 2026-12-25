package parentturn

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Holder struct {
	Arrow    domain.Namespace
	Doing    domain.ArrowState
	JobID    string
	Extended domain.Namespace
	Parent   domain.Namespace
	Dropping []domain.Namespace
}

func (h Holder) family() domain.Namespace {
	if h.Extended != "" {
		return h.Extended.BareNamespace()
	}
	return h.Arrow.BareNamespace()
}

func (h Holder) isLeaving() bool {
	return h.Doing == domain.ArrowStateUninstalling
}

func (h Holder) isHinderedBy(
	other Holder,
) bool {
	switch {
	case h.isLeaving() && other.isLeaving():
		return h.Arrow == other.Arrow
	case h.isLeaving():
		return h.takesAlong(other)
	case other.isLeaving():
		return other.takesAlong(h)
	}
	return true
}

func (h Holder) takesAlong(
	job Holder,
) bool {
	return job.Arrow == h.Arrow || job.Parent == h.Arrow
}

func (h Holder) dropsWith(
	other Holder,
) bool {
	return slices.ContainsFunc(h.Dropping, func(ns domain.Namespace) bool { return slices.Contains(other.Dropping, ns) })
}
