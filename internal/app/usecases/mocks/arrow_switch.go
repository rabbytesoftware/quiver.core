package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockArrow) FetchVersion(
	_ context.Context,
	ns domain.Namespace,
) (manifest.Fetched, error) {
	return manifest.Fetched{
		Arrow:   &domain.Arrow{Namespace: ns},
		Release: domain.Available{Ref: ns.Ref(), Commit: "c9"},
	}, nil
}

func (m *MockArrow) GuardNames(
	interface {
		EnterName(
			op string,
			ns domain.Namespace,
		) (leave func(), err error)
		UseName(
			op string,
			ns domain.Namespace,
		) (leave func(), err error)
		EnterNeeds(
			op string,
			arrows ...*domain.Arrow,
		) (leave func(), err error)
	},
) {
}

func (m *MockArrow) RefetchVersion(
	_ context.Context,
	ns domain.Namespace,
	release domain.Available,
) (manifest.Fetched, error) {
	return manifest.Fetched{Arrow: &domain.Arrow{Namespace: ns}, Release: release}, nil
}

func (m *MockArrow) ReleaseName(
	context.Context,
	domain.Namespace,
) error {
	return nil
}
