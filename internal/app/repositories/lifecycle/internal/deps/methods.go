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
	if errors.Is(err, apperrors.ErrStateUnreadable) {
		slog.WarnContext(ctx, "methods: the arrow's state is unreadable, so only its own ports are named", "ns", arrow.Namespace, "err", err)
		return entries, nil
	}
	if err != nil {
		return nil, fmt.Errorf("methods: get state: %w", err)
	}
	if !state.IsInstalled() {
		return entries, nil
	}
	opened, err := d.openedByServices(ctx, arrow.Namespace)
	if err != nil {
		slog.WarnContext(ctx, "methods: a service is unreadable, so only the arrow's own ports are named", "ns", arrow.Namespace, "err", err)
		return entries, nil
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
	ns domain.Namespace,
) (opened []consent.Permission, err error) {
	services, err := d.ServicesOf(ctx, ns)
	if err != nil {
		return nil, err
	}
	for _, name := range services {
		service, err := d.arrow.Get(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("service %s: %w", name, err)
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
