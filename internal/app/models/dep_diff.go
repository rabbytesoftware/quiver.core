package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type DepDiff struct {
	Added       []domain.DependencyEdge
	Removed     []domain.DependencyEdge
	Constrained []ConstrainedDep
}

func (d DepDiff) Lost() []domain.Namespace {
	lost := make([]domain.Namespace, 0, len(d.Removed)+len(d.Constrained))
	for _, edge := range d.Removed {
		lost = append(lost, edge.Identity())
	}
	for _, changed := range d.Constrained {
		lost = append(lost, changed.Before())
	}
	return lost
}
