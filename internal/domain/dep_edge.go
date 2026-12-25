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
	installed := slices.DeleteFunc(slices.Clone(matching), func(version Arrow) bool { return version.InstalledAt.IsZero() })
	if len(installed) == 0 {
		return matching[0].Namespace, true
	}
	standing := slices.IndexFunc(installed, func(version Arrow) bool { return !version.Dropped })
	if standing >= 0 {
		return installed[standing].Namespace, true
	}
	return slices.MinFunc(installed, byInstall).Namespace, true
}

func byInstall(
	one Arrow,
	other Arrow,
) int {
	return one.InstalledAt.Compare(other.InstalledAt)
}
