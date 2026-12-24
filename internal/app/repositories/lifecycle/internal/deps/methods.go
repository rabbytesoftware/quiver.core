package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/consent"
)

func (d *deps) Methods(
	ctx context.Context,
	arrow domain.Arrow,
) ([]domain.MethodEntry, error) {
	entries := d.runtime.Methods(arrow)
	starts := slices.IndexFunc(entries, isExecute)
	if starts < 0 {
		return entries, nil
	}
	state, err := d.runtime.GetState(ctx, arrow.Namespace)
	if err != nil {
		return nil, fmt.Errorf("methods: get state: %w", err)
	}
	if needsInstall(state) {
		return entries, nil
	}
	services, err := d.servicesOf(ctx, arrow.Namespace)
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrFetchFailed) {
		slog.WarnContext(ctx, "methods: a service is missing, so the arrow can't start", "ns", arrow.Namespace, "err", err)
		return entries, nil
	}
	if err != nil {
		return nil, fmt.Errorf("methods: %w", err)
	}
	opened, err := d.openedByServices(ctx, services)
	if err != nil {
		return nil, fmt.Errorf("methods: %w", err)
	}
	entries[starts].Consent = consent.For(append(entries[starts].Consent.Permissions, opened...))
	return entries, nil
}

func isExecute(
	entry domain.MethodEntry,
) bool {
	return entry.Name == domain.MethodExecute
}

func (d *deps) openedByServices(
	ctx context.Context,
	services []domain.Namespace,
) (opened []consent.Permission, err error) {
	for _, ns := range services {
		service, err := d.arrow.Get(ctx, ns)
		if err != nil {
			return nil, fmt.Errorf("service %s: %w", ns, err)
		}
		opened = append(opened, permissionsToRun(d.runtime.Methods(*service))...)
	}
	return opened, nil
}

func permissionsToRun(
	entries []domain.MethodEntry,
) []consent.Permission {
	starts := slices.IndexFunc(entries, isExecute)
	if starts < 0 {
		return nil
	}
	return entries[starts].Consent.Permissions
}
