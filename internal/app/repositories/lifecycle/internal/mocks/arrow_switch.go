package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockSwitchedArrow struct {
	RefetchVersionFn func(
		ctx context.Context,
		ns domain.Namespace,
		release domain.Available,
	) (manifest.Fetched, error)
	RequireAcceptedFn func(
		ctx context.Context,
		ns domain.Namespace,
		version *domain.Arrow,
	) error
	FetchVersionFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error)
	Retargeted []domain.Namespace
}

func (m *MockSwitchedArrow) FetchVersion(
	ctx context.Context,
	ns domain.Namespace,
) (manifest.Fetched, error) {
	if m.FetchVersionFn != nil {
		return m.FetchVersionFn(ctx, ns)
	}
	return manifest.Fetched{
		Arrow:   &domain.Arrow{Namespace: ns},
		Release: domain.Available{Ref: ns.Ref(), Commit: "c9"},
	}, nil
}

func (m *MockSwitchedArrow) Retarget(
	_ context.Context,
	_ domain.Namespace,
	to domain.Namespace,
	_ models.Release,
) error {
	m.Retargeted = append(m.Retargeted, to)
	return nil
}

func (m *MockSwitchedArrow) RecordUsage(
	context.Context,
	domain.Namespace,
) error {
	return nil
}

func (m *MockSwitchedArrow) RefetchVersion(
	ctx context.Context,
	ns domain.Namespace,
	release domain.Available,
) (manifest.Fetched, error) {
	if m.RefetchVersionFn == nil {
		return manifest.Fetched{Arrow: &domain.Arrow{Namespace: ns}, Release: release}, nil
	}
	return m.RefetchVersionFn(ctx, ns, release)
}

func (m *MockSwitchedArrow) ReleaseName(
	context.Context,
	domain.Namespace,
) error {
	return nil
}

func (m *MockSwitchedArrow) RequireAccepted(
	ctx context.Context,
	ns domain.Namespace,
	version *domain.Arrow,
) error {
	if m.RequireAcceptedFn == nil {
		return nil
	}
	return m.RequireAcceptedFn(ctx, ns, version)
}
