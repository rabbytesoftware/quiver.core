package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ConstrainedDep struct {
	Namespace     domain.Namespace
	OldConstraint string
	NewConstraint string
}

func (d ConstrainedDep) Before() domain.Namespace {
	return domain.DependencyEdge{Namespace: d.Namespace, Constraint: d.OldConstraint}.Identity()
}

func (d ConstrainedDep) After() domain.Namespace {
	return domain.DependencyEdge{Namespace: d.Namespace, Constraint: d.NewConstraint}.Identity()
}
