package domain

import (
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

func (e DependencyEdge) Means(
	ns Namespace,
) bool {
	selector := e.Selector()
	return e.Namespace.BareNamespace() == ns.BareNamespace() && (selector == "" || strings.EqualFold(selector, ns.Ref()))
}

func (e DependencyEdge) Meant(
	versions []Arrow,
) (meant Namespace, found bool) {
	matching := slices.DeleteFunc(slices.Clone(versions), func(version Arrow) bool { return !e.Means(version.Namespace) })
	if len(matching) == 0 {
		return "", false
	}
	standing := slices.IndexFunc(matching, func(version Arrow) bool { return !version.InstalledAt.IsZero() && !version.Brought })
	return matching[max(standing, 0)].Namespace, true
}
