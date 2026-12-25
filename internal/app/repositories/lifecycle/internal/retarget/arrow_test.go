package retarget

import (
	"context"
	"errors"
	"maps"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func versionOf(
	ns domain.Namespace,
	commit string,
) manifest.Fetched {
	return manifest.Fetched{
		Arrow:    &domain.Arrow{Namespace: ns, SelectorKind: domain.SelectorPointerChannel},
		Raw:      []byte(ns.Ref() + " " + commit),
		Filename: "ARROW.md",
		Release:  domain.Available{Ref: ns.Ref(), Commit: commit},
	}
}

func (w *world) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if w.rows[ns] == nil {
		return nil, apperrors.ErrNotFound
	}
	return w.rows[ns], w.failing["get"]
}

func (w *world) Exists(
	_ context.Context,
	ns domain.Namespace,
) (bool, error) {
	return w.rows[ns] != nil, w.failing["exists"]
}

func (w *world) ListRows(
	context.Context,
) ([]domain.Namespace, error) {
	return slices.Collect(maps.Keys(w.rows)), nil
}

func (w *world) FetchVersion(
	context.Context,
	domain.Namespace,
) (manifest.Fetched, error) {
	return w.newest, w.failing["fetch"]
}

func (w *world) RefetchVersion(
	_ context.Context,
	ns domain.Namespace,
	release domain.Available,
) (manifest.Fetched, error) {
	again := versionOf(ns, release.Commit)
	again.Raw, again.Release, again.Arrow.SelectorKind = []byte("again"), release, ""
	return again, w.failing["fetch again"]
}

func (w *world) Retarget(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
	release models.Release,
) error {
	if err := errors.Join(ctx.Err(), w.call("retarget")); err != nil {
		return err
	}
	if w.rows[to] != nil {
		return nil
	}
	next := *w.rows[from]
	next.Namespace = to
	next.SwitchedFrom = from
	next.SelectorKind = release.SelectorKind
	next.Resolved = domain.Resolved{Ref: release.Target.Ref, Commit: release.Target.Commit}
	w.rows[to] = &next
	w.unmark(w.added)
	return nil
}

func (w *world) Remove(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := w.call("remove"); err != nil {
		return err
	}
	if w.rows[ns] == nil {
		return apperrors.ErrNotFound
	}
	delete(w.rows, ns)
	delete(w.folders, ns)
	return nil
}

func (w *world) RecordUsage(
	_ context.Context,
	ns domain.Namespace,
) error {
	return w.call("measure " + ns.Ref())
}

func (w *world) ReleaseName(
	context.Context,
	domain.Namespace,
) error {
	return w.failing["release"]
}

func (w *world) KeepTarget(
	ns domain.Namespace,
	target manifest.Fetched,
) error {
	w.kept[ns] = target
	return w.failing["keep"]
}

func (w *world) Target(
	ns domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	kept, isKept := w.kept[ns]
	if !isKept || kept.Release != release {
		return nil
	}
	return &kept
}

func handOver(
	things map[domain.Namespace]string,
	from domain.Namespace,
	to domain.Namespace,
) {
	thing, isThere := things[from]
	if !isThere {
		return
	}
	delete(things, from)
	things[to] = thing
}

func (w *world) Rehome(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
	_ func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) error {
	if err := w.call("folder"); err != nil {
		return err
	}
	handOver(w.folders, from, to)
	w.moved = map[domain.Namespace]domain.Namespace{to: from}
	return nil
}

func (w *world) MovedFolders() (map[domain.Namespace]domain.Namespace, error) {
	return w.moved, nil
}

func (w *world) Reassign(
	_ context.Context,
	from string,
	to string,
) error {
	if err := w.call("ports"); err != nil {
		return err
	}
	handOver(w.ports, domain.Namespace(from), domain.Namespace(to))
	return nil
}
