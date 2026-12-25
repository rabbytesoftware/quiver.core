package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type DepDiff struct {
	Added       []domain.Namespace
	Removed     []domain.Namespace
	Constrained []ConstrainedDep
}
