package advance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const knownAnswerLimit = 10 * time.Second

func (a *advancer) readTarget(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) (manifest.Fetched, error) {
	known, held := a.knownAt(ctx, ns, target)
	if !held {
		return a.askTarget(ctx, ns, target)
	}
	asking, cancel := context.WithTimeout(ctx, knownAnswerLimit)
	defer cancel()
	fetched, err := a.askTarget(asking, ns, target)
	if ctx.Err() != nil || !errors.Is(err, apperrors.ErrFetchFailed) {
		return fetched, err
	}
	slog.WarnContext(ctx, "arrow: the host does not answer, using the manifest that was read before",
		"ns", ns, "ref", target.Ref, "commit", target.Commit, "err", err)
	return known, nil
}

func (a *advancer) askTarget(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) (manifest.Fetched, error) {
	m, raw, filename, err := a.manifestAt(ctx, ns, target, false)
	if err != nil {
		return manifest.Fetched{}, fmt.Errorf("fetch target %s: %w", ns, MapResolveErr(err))
	}
	m.Namespace = ns
	fetched := manifest.Fetched{Arrow: m, Raw: raw, Filename: filename, Release: target}
	a.known.keep(ns, fetched)
	return fetched, nil
}

func (a *advancer) knownAt(
	ctx context.Context,
	ns domain.Namespace,
	release domain.Available,
) (manifest.Fetched, bool) {
	if known, held := a.known.at(ns, release); held {
		return known, true
	}
	m, file, cached := a.store.CachedAtCommit(ctx, ns, release)
	return manifest.Fetched{Arrow: m, Raw: file.Content, Filename: file.Filename, Release: release}, cached
}

func (a *advancer) keepInstalled(
	ctx context.Context,
	ns domain.Namespace,
) {
	row, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		slog.WarnContext(ctx, "arrow: read the installed version to keep its manifest", "ns", ns, "err", err)
		return
	}
	installed := domain.Available{Ref: row.Resolved.Ref, Commit: row.Resolved.Commit}
	if known, held := a.knownAt(ctx, ns, installed); held {
		a.known.keep(ns, known)
	}
}
