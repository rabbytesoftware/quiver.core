package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) installDeps(
	ctx context.Context,
	ns domain.Namespace,
) error {
	plan, err := d.graph.Resolve(ctx, ns)
	if err != nil {
		return fmt.Errorf("install: resolve deps: %w", err)
	}
	if err := d.installPlan(ctx, plan); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	return nil
}

func needsInstall(
	state domain.ArrowState,
) bool {
	return state == "" ||
		state == domain.ArrowStateAbsent ||
		state == domain.ArrowStateInstalling ||
		state == domain.ArrowStateRemoved
}

// advanceToAvailable moves a row nothing is installed from, and that a check
// found behind its selector, onto the freshest target of that selector: it is
// judged again against the remote, so a release cut since the check is the
// one installed, and ${REF} names it. A re-check that cannot answer falls
// back to the recorded target, and a target whose manifest cannot be read
// never blocks the install of what the row records.
func (d *deps) advanceToAvailable(
	ctx context.Context,
	ns domain.Namespace,
) error {
	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state != "" && state != domain.ArrowStateAbsent && state != domain.ArrowStateRemoved {
		return nil
	}
	row, err := d.arrow.Get(ctx, ns)
	if err != nil {
		return fmt.Errorf("get row: %w", err)
	}
	if row == nil || row.Available == nil {
		return nil
	}
	target, err := d.arrow.CheckAvailable(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "install: re-check the release ahead, acting on the recorded one",
			"ns", ns, "ahead", row.Available.Ref, "err", err)
		target = row.Available
	}
	if target == nil {
		return nil
	}

	err = d.arrow.Advance(ctx, ns, *target)
	if err == nil {
		return nil
	}
	isLeftOut := errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrFetchFailed) || errors.Is(err, apperrors.ErrExtensionNotAccepted)
	if !isLeftOut {
		return fmt.Errorf("advance to %s: %w", target.Ref, err)
	}
	slog.WarnContext(ctx, "install: the release ahead cannot be taken, installing the recorded one",
		"ns", ns, "ahead", target.Ref, "err", err)
	return nil
}

// beginInstall begins ns's install unless its runtime already has one, and
// reports whether it tried. Only a row that still needs an install takes its
// bracket, so an update installing its dependencies never waits on the
// bracket of an installed row, which may be its own or another update's.
func (d *deps) beginInstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("get state: %w", err)
	}
	if !needsInstall(state) {
		return false, nil
	}

	closeBracket, err := d.brackets.Open(ctx, ns)
	if err != nil {
		return false, err
	}
	defer closeBracket()
	return d.beginInstallHeld(ctx, ns, vars)
}

// beginInstallHeld reads the state again under ns's bracket, so a catalog
// advance of ns cannot land while the install is assembled from the row it
// is leaving.
func (d *deps) beginInstallHeld(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("get state: %w", err)
	}
	if !needsInstall(state) {
		return false, nil
	}
	return true, d.runtime.BeginInstall(ctx, ns, vars)
}

func (d *deps) installPlan(
	ctx context.Context,
	plan models.Plan,
) error {
	identities := make(map[domain.Namespace]domain.Namespace, len(plan))
	for _, entry := range plan {
		identity, err := d.ensureDependency(ctx, entry.Namespace)
		if err != nil {
			return err
		}
		identities[entry.Namespace] = identity
	}

	for _, entry := range plan {
		if err := d.installOneDep(ctx, identities[entry.Namespace]); err != nil {
			return err
		}
	}
	return nil
}

func (d *deps) ensureDependency(
	ctx context.Context,
	declared domain.Namespace,
) (domain.Namespace, error) {
	row, isThere, err := d.catalogued(ctx, declared)
	if err != nil || isThere {
		return row, err
	}

	identity, err := d.arrow.AddDependency(ctx, declared)
	if err != nil {
		return "", fmt.Errorf("add dep %s: %w", declared, err)
	}
	return identity, nil
}

func (d *deps) installOneDep(ctx context.Context, depNs domain.Namespace) error {
	ch, unsub, err := d.runtime.ListenEnded(ctx, depNs)
	if err != nil {
		return fmt.Errorf("install dep %s: listen: %w", depNs, err)
	}
	defer unsub()

	tried, beErr := d.beginInstall(ctx, depNs, nil)
	if beErr != nil && !errors.Is(beErr, apperrors.ErrStateViolation) {
		return fmt.Errorf("install dep %s: %w", depNs, beErr)
	}
	if !tried {
		return nil
	}

	select {
	case rt := <-ch:
		if rt.LastReturn != nil && rt.LastReturn.Outcome != domainRuntime.ExecutionOutcomeSuccess {
			return fmt.Errorf("install dep %s: install failed", depNs)
		}
		return nil
	case <-ctx.Done():
		slog.ErrorContext(ctx, "install dep: timeout waiting for install", "dep", depNs)
		return ctx.Err()
	}
}

func (d *deps) catalogued(
	ctx context.Context,
	declared domain.Namespace,
) (row domain.Namespace, isThere bool, err error) {
	if declared.Ref() == "" {
		return d.installedOf(ctx, declared)
	}
	exists, err := d.arrow.Exists(ctx, declared)
	if err != nil {
		return "", false, fmt.Errorf("check dep %s: %w", declared, err)
	}
	return declared, exists, nil
}

func (d *deps) installedOf(
	ctx context.Context,
	repository domain.Namespace,
) (row domain.Namespace, isInstalled bool, err error) {
	row, err = d.arrow.ResolveCatalogued(ctx, repository)
	if errors.Is(err, apperrors.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("check dep %s: %w", repository, err)
	}
	state, err := d.runtime.GetState(ctx, row)
	if err != nil {
		return "", false, fmt.Errorf("get state of %s: %w", row, err)
	}
	return row, !state.IsGone(), nil
}
