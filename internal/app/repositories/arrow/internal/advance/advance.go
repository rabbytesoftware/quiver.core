package advance

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

// Advancer moves catalog rows: it records what is ahead of a row, stages a
// target's manifest, advances a row in place and adopts installed state.
type Advancer interface {
	Add(
		ctx context.Context,
		ns domain.Namespace,
	) error
	// Advance moves ns's row in place to target, refreshing its cached
	// manifest to the one at target's commit.
	Advance(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) error
	// Adopt registers already-installed state for ns from manifest bytes the
	// caller holds, named filename, creating the row or advancing it, without
	// any network.
	Adopt(
		ctx context.Context,
		ns domain.Namespace,
		kind domain.SelectorKind,
		resolved domain.Resolved,
		manifest []byte,
		filename string,
	) error
	// AdoptInstalled registers resolvedRef, settled against the live remote,
	// as what ns's identity already has installed, and adopts it.
	AdoptInstalled(
		ctx context.Context,
		ns domain.Namespace,
		resolvedRef string,
	) error
	// CheckAvailable re-resolves ns against a live snapshot, records what is
	// ahead of it as its Available (nil when current) and returns it.
	CheckAvailable(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Available, error)
	// TargetUnmoved reports whether target's ref still stands at target's
	// commit on the remote right now.
	TargetUnmoved(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (bool, error)
	// RefreshToTarget stages the manifest at target's commit on ns's row,
	// leaving what is installed untouched, and returns it.
	RefreshToTarget(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, error)
	ResolveRelease(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	Save(
		ctx context.Context,
		row domain.Arrow,
	) error
	RenewDraft(
		ctx context.Context,
		ns domain.Namespace,
	) error
	// AddDependency catalogues the row a dependency declaration installs, if
	// it is not catalogued yet, and returns its identity.
	AddDependency(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	RecordAvailable(
		ctx context.Context,
		ns domain.Namespace,
		judge Judge,
	) (*domain.Available, bool, error)
	CountUsage(
		ctx context.Context,
		ns domain.Namespace,
	) *diskusage.Usage
}

type advancer struct {
	store              arrowstore.Store
	axArrow            asynx.Asynx[domain.Arrow]
	vault              vault.Vault
	manifold           manifold.Manifold
	markIfPreinstalled func(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) error
	// syncBadge pushes the row's Available onto the runtime badge.
	syncBadge func(ctx context.Context, ns domain.Namespace)
}

func New(
	store arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	markIfPreinstalled func(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) error,
	syncBadge func(
		ctx context.Context,
		ns domain.Namespace,
	),
) Advancer {
	return &advancer{
		store:              store,
		axArrow:            axArrow,
		vault:              v,
		manifold:           m,
		markIfPreinstalled: markIfPreinstalled,
		syncBadge:          syncBadge,
	}
}

func (a *advancer) Advance(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) error {
	if target.Commit == "" {
		return fmt.Errorf("advance %s: target has no commit: %w", ns, apperrors.ErrInvalidNamespace)
	}

	current, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("advance %s: %w", ns, apperrors.FromRead(err))
	}

	m, raw, filename, err := a.manifestAt(ctx, ns, target, true)
	if err != nil {
		return fmt.Errorf("advance %s: %w", ns, apperrors.FromResolve(err))
	}
	if err := a.requireAccepted(ctx, ns, &current, m, target.Ref); err != nil {
		return fmt.Errorf("advance %s: %w", ns, err)
	}

	if err := a.replaceCachedManifest(ctx, ns, cacheableAt(m, raw, filename, target)); err != nil {
		return fmt.Errorf("advance %s: %w", ns, err)
	}

	command := advanceTo(ns, m, domain.Resolved{Ref: target.Ref, Commit: target.Commit, Fingerprint: target.Commit})
	command.KeepNewerAvailable = true
	if !current.InstalledAt.IsZero() {
		command.Usage = a.CountUsage(ctx, ns)
	}
	return mapSendErr("advance", ns, a.sendRetryingConflicts(ctx, command))
}

// Adopt parses manifest locally and records it, with resolved, as what ns
// has installed: a new user-installed row when ns is absent, an advance when
// resolved moved, a manifest refresh when only the manifest changed, and
// nothing at all when the row already holds both — Adopt runs on every core
// boot. The cache is replaced, under filename, exactly when the row is
// written, so the two never disagree. Whoever adopts a row installed it, so
// an existing row without the user-installed flag gets it back.
func (a *advancer) Adopt(
	ctx context.Context,
	ns domain.Namespace,
	kind domain.SelectorKind,
	resolved domain.Resolved,
	manifest []byte,
	filename string,
) error {
	if ns.Validate() != nil || ns.Ref() == "" || manifold.HasEmptyComponent(ns.Ref()) {
		return fmt.Errorf("adopt %s: %w", ns, apperrors.ErrInvalidNamespace)
	}
	if filename == "" {
		return fmt.Errorf("adopt %s: manifest has no filename: %w", ns, apperrors.ErrInvalidManifest)
	}

	m, err := a.manifold.ParseArrow(manifest)
	if err != nil {
		return fmt.Errorf("adopt %s: %w: %w", ns, apperrors.ErrInvalidManifest, err)
	}
	cache := cacheableAt(m, manifest, filename, domain.Available{Ref: resolved.Ref, Commit: resolved.Commit})

	exists, err := a.axArrow.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("adopt %s: %w", ns, err)
	}
	if !exists {
		m.UserInstalled, m.SelectorKind, m.Resolved = true, kind, resolved
		return a.adoptNew(ctx, ns, m, cache)
	}

	current, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("adopt %s: %w", ns, apperrors.FromRead(err))
	}
	if err := a.adoptOnto(ctx, ns, current, m, resolved, cache); err != nil {
		return err
	}
	if current.UserInstalled {
		return nil
	}
	_, err = a.axArrow.SendWait(ctx, arrowcmds.SetUserInstalled{Namespace: ns})
	return mapSendErr("adopt", ns, err)
}

// AdoptInstalled leaves the runtime alone, as the core's own adoption does:
// whether anything is installed stays the runtime's to report.
func (a *advancer) AdoptInstalled(
	ctx context.Context,
	ns domain.Namespace,
	resolvedRef string,
) error {
	adoption, err := a.store.ResolveAdoption(ctx, ns, resolvedRef)
	if err != nil {
		return fmt.Errorf("adopt installed: %w", apperrors.FromResolve(err))
	}
	return a.Adopt(ctx, adoption.Identity, adoption.Kind, adoption.Resolved, adoption.Manifest, adoption.Filename)
}

func (a *advancer) adoptNew(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
	cache vault.ManifestFile,
) error {
	if err := a.requireAccepted(ctx, ns, &domain.Arrow{}, arrow, arrow.Resolved.Ref); err != nil {
		return fmt.Errorf("adopt %s: %w", ns, err)
	}
	if err := a.replaceCachedManifest(ctx, ns, cache); err != nil {
		return fmt.Errorf("adopt %s: %w", ns, err)
	}
	if arrow.Resolved.Commit != "" {
		arrow.InstalledAt, arrow.Usage = time.Now().UTC(), a.CountUsage(ctx, ns)
	}
	return mapCreateErr("adopt", ns, a.create(ctx, ns, arrow))
}

func (a *advancer) adoptOnto(
	ctx context.Context,
	ns domain.Namespace,
	current domain.Arrow,
	m *domain.Arrow,
	resolved domain.Resolved,
	cache vault.ManifestFile,
) error {
	if resolved.Commit == "" && resolved.Ref == current.Resolved.Ref {
		resolved = current.Resolved
	}
	advance := current.Resolved != resolved
	if !advance && sameManifest(&current, m) {
		return nil
	}
	if err := a.requireAccepted(ctx, ns, &current, m, resolved.Ref); err != nil {
		return fmt.Errorf("adopt %s: %w", ns, err)
	}
	if err := a.replaceCachedManifest(ctx, ns, cache); err != nil {
		return fmt.Errorf("adopt %s: %w", ns, err)
	}
	if advance {
		command := advanceTo(ns, m, resolved)
		command.InstalledAt, command.Usage = time.Now().UTC(), a.CountUsage(ctx, ns)
		return mapSendErr("advance", ns, a.sendRetryingConflicts(ctx, command))
	}
	err := a.sendRetryingConflicts(ctx, arrowcmds.RefreshManifest{
		Namespace: ns,
		ArrowMeta: m.ArrowMeta,
		Variables: m.Variables,
		Netbridge: m.Netbridge,
		Targets:   m.Targets,
		Extending: m.Extending,
		Readme:    m.Readme,
	})
	return mapSendErr("adopt", ns, err)
}

func (a *advancer) requireAccepted(
	ctx context.Context,
	ns domain.Namespace,
	current *domain.Arrow,
	brought *domain.Arrow,
	ref string,
) error {
	extends := cmp.Or(current.Extends, brought.Extends)
	if extends == nil {
		return nil
	}
	var versions []domain.Arrow
	if !sameManifest(current, brought) {
		rows, err := a.store.ListRepository(ctx, extends.Arrow)
		if err != nil {
			return fmt.Errorf("versions of %s: %w", extends.Arrow, err)
		}
		versions = rows
	}
	extension := *brought
	extension.Namespace, extension.Resolved.Ref = ns, ref
	return apperrors.FromExtensionFit(ns, manifold.ExtensionFit(versions, extends.Arrow, extension, domain.CurrentOS()))
}

// sameManifest compares the manifest fields a row stores through their JSON
// form, the form the row itself is persisted in, so a field the encoding
// drops can never make an unchanged manifest look different.
func sameManifest(
	row *domain.Arrow,
	parsed *domain.Arrow,
) bool {
	a, errA := json.Marshal(manifestOf(row))
	b, errB := json.Marshal(manifestOf(parsed))
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

func manifestOf(
	a *domain.Arrow,
) domain.Arrow {
	return domain.Arrow{
		ArrowMeta: a.ArrowMeta,
		Variables: a.Variables,
		Netbridge: a.Netbridge,
		Targets:   a.Targets,
		Extending: a.Extending,
		Readme:    a.Readme,
	}
}

// replaceCachedManifest deletes before writing because PutArrow only
// overwrites a file of the same name: a manifest cached as ARROW.md would
// otherwise survive next to a replacement named arrow.yaml.
func (a *advancer) replaceCachedManifest(
	ctx context.Context,
	ns domain.Namespace,
	file vault.ManifestFile,
) error {
	if err := a.vault.DeleteArrow(ctx, ns); err != nil {
		return fmt.Errorf("purge cached manifest: %w", err)
	}
	if err := a.vault.PutArrow(ctx, ns, file); err != nil {
		return arrowstore.CacheError(err)
	}
	return nil
}

func (a *advancer) CountUsage(
	ctx context.Context,
	ns domain.Namespace,
) *diskusage.Usage {
	usage, err := a.vault.Usage(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "arrow: disk usage not counted", "ns", ns, "err", err)
		return nil
	}
	return &usage
}

func advanceTo(
	ns domain.Namespace,
	m *domain.Arrow,
	resolved domain.Resolved,
) arrowcmds.AdvanceArrow {
	return arrowcmds.AdvanceArrow{
		Namespace: ns,
		ArrowMeta: m.ArrowMeta,
		Variables: m.Variables,
		Netbridge: m.Netbridge,
		Targets:   m.Targets,
		Extending: m.Extending,
		Readme:    m.Readme,
		Resolved:  resolved,
	}
}

// sendRetryingConflicts resends a write whose event depends only on the row
// existing while it fails with ErrPipelineFailed. The event is idempotent, so
// resending one that did commit is harmless, and giving up would leave the
// vault cache the caller already swapped disagreeing with the row.
func (a *advancer) sendRetryingConflicts(
	ctx context.Context,
	cmd asynxModels.Command[domain.Arrow],
) error {
	for attempt := 1; ; attempt++ {
		_, err := a.axArrow.SendWait(ctx, cmd)
		if err == nil || !errors.Is(err, asynxModels.ErrPipelineFailed) || attempt == maxWriteAttempts {
			return err
		}
	}
}

func mapSendErr(
	op string,
	ns domain.Namespace,
	err error,
) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
		return fmt.Errorf("%s %s: %w", op, ns, apperrors.ErrStateViolation)
	}
	return fmt.Errorf("%s %s: %w", op, ns, err)
}

// cacheableAt is the vault entry for m, read at release.
func cacheableAt(
	m *domain.Arrow,
	raw []byte,
	filename string,
	release domain.Available,
) vault.ManifestFile {
	file := arrowstore.Cacheable(m, raw, filename)
	file.Ref = release.Ref
	file.Commit = release.Commit
	return file
}

// manifestAt is ns's manifest at target's commit. reuse takes the copy the
// vault holds for that exact commit when there is one; a refresh that must
// see what the host serves now passes false. A definitive absence is
// recorded so a version check stops offering the target.
func (a *advancer) manifestAt(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
	reuse bool,
) (*domain.Arrow, []byte, string, error) {
	if reuse {
		if m, file, ok := a.store.CachedAtCommit(ctx, ns, target); ok {
			return m, file.Content, file.Filename, nil
		}
	}
	m, raw, filename, err := a.manifold.ResolveArrowAtCommit(ctx, ns, target.Ref, target.Commit)
	if err == nil {
		return m, raw, filename, nil
	}
	if errors.Is(err, manifoldresolver.ErrNotFound) {
		a.store.RecordAbsent(ctx, ns, target)
	}
	return nil, nil, "", apperrors.FromResolve(err)
}
