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

const answerLimit = 10 * time.Second

func (a *advancer) readTarget(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
	known *manifest.Fetched,
) (manifest.Fetched, error) {
	if known == nil {
		known = a.cachedTarget(ctx, ns, target)
	}
	if known == nil {
		return a.askTarget(ctx, ns, target)
	}
	asking, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()
	fetched, err := a.askTarget(asking, ns, target)
	if ctx.Err() != nil || !errors.Is(err, apperrors.ErrFetchFailed) {
		return fetched, err
	}
	slog.WarnContext(ctx, "arrow: the host does not answer, using the manifest that was read before",
		"ns", ns, "ref", target.Ref, "commit", target.Commit, "err", err)
	return *known, nil
}

func (a *advancer) targetOnce(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
	known *manifest.Fetched,
) (manifest.Fetched, error) {
	if cached := a.cachedTarget(ctx, ns, target); cached != nil {
		return *cached, nil
	}
	if known != nil {
		return *known, nil
	}
	return a.askTarget(ctx, ns, target)
}

func (a *advancer) cachedTarget(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) *manifest.Fetched {
	m, file, cached := a.manifests.CachedAtCommit(ctx, ns, target)
	if !cached {
		return nil
	}
	return &manifest.Fetched{Arrow: m, Raw: file.Content, Filename: file.Filename, Release: target}
}

func (a *advancer) askTarget(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) (manifest.Fetched, error) {
	m, raw, filename, err := a.manifestAt(ctx, ns, target)
	if err != nil {
		return manifest.Fetched{}, fmt.Errorf("fetch target %s: %w", ns, apperrors.FromResolve(err))
	}
	m.Namespace = ns
	return manifest.Fetched{Arrow: m, Raw: raw, Filename: filename, Release: target}, nil
}
