package domain

import (
	"cmp"
	"slices"
	"strings"
)

type DepType string

const (
	ToolDep    DepType = "tool"
	ServiceDep DepType = "service"
)

type DependencyEdge struct {
	Namespace  Namespace
	Constraint string
	Type       DepType
}

func (e DependencyEdge) Identity() Namespace {
	bare := e.Namespace.BareNamespace()
	selector := e.Selector()
	if selector == "" {
		return bare
	}
	return bare.WithRef(selector)
}

func (e DependencyEdge) Selector() string {
	if e.Constraint != "" {
		return e.Constraint
	}
	return e.Namespace.Ref()
}

func (e DependencyEdge) Allows(
	ns Namespace,
) bool {
	selector := e.Selector()
	return e.Namespace.BareNamespace() == ns.BareNamespace() && (selector == "" || strings.EqualFold(selector, ns.Ref()))
}

func (e DependencyEdge) StandsFor(
	versions []Arrow,
) (row Namespace, found bool) {
	allowed := slices.DeleteFunc(slices.Clone(versions), func(version Arrow) bool { return !e.Allows(version.Namespace) })
	if len(allowed) == 0 {
		return "", false
	}
	return slices.MinFunc(allowed, byPreference).Namespace, true
}

func byPreference(
	one Arrow,
	other Arrow,
) int {
	return cmp.Or(
		trueFirst(one.stands(), other.stands()),
		trueFirst(one.UserInstalled, other.UserInstalled),
		other.InstalledAt.Compare(one.InstalledAt),
		cmp.Compare(other.Namespace, one.Namespace),
	)
}

func (a Arrow) stands() bool {
	return !a.InstalledAt.IsZero() && !a.Brought
}

func trueFirst(
	one bool,
	other bool,
) int {
	if one == other {
		return 0
	}
	if one {
		return -1
	}
	return 1
}
