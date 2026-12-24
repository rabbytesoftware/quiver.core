package advance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type Advancer interface {
	Advance(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) error
	NewestAccepted(
		ctx context.Context,
		ns domain.Namespace,
		accepts func(extension domain.Arrow) bool,
	) (*domain.Arrow, error)
	NewestFitting(
		ctx context.Context,
		identity domain.Namespace,
		newest *domain.Arrow,
	) (*domain.Arrow, error)
	Adopt(
		ctx context.Context,
		ns domain.Namespace,
		kind domain.SelectorKind,
		resolved domain.Resolved,
		raw []byte,
		filename string,
	) error
	AdoptInstalled(
		ctx context.Context,
		ns domain.Namespace,
		resolvedRef string,
	) error
	CheckAvailable(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Available, error)
	TargetUnmoved(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (bool, error)
	RefreshToTarget(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, error)
	FetchTarget(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
		known *manifest.Fetched,
	) (manifest.Fetched, error)
	InstalledManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error)
	StageTarget(
		ctx context.Context,
		ns domain.Namespace,
		target manifest.Fetched,
	) (*domain.Arrow, error)
	AddDependency(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	RecordAvailable(
		ctx context.Context,
		ns domain.Namespace,
		judge Judge,
	) (*domain.Available, bool, error)
}

type advancer struct {
	releases  Releases
	absences  Absences
	manifests Manifests
	axArrow   asynx.Asynx[domain.Arrow]
	vault     vault.Vault
	manifold  manifold.Manifold

	syncBadge func(ctx context.Context, ns domain.Namespace)
	checkFit  FitCheck
}

func New(
	releases Releases,
	absences Absences,
	manifests Manifests,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	syncBadge func(ctx context.Context, ns domain.Namespace),
	checkFit FitCheck,
) Advancer {
	return &advancer{
		releases:  releases,
		absences:  absences,
		manifests: manifests,
		axArrow:   axArrow,
		vault:     v,
		manifold:  m,
		syncBadge: syncBadge,
		checkFit:  checkFit,
	}
}

func (a *advancer) identityExists(
	ctx context.Context,
	identity domain.Namespace,
) (bool, error) {
	return a.axArrow.Exists(ctx, identity.String())
}

func (a *advancer) Advance(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) error {
	if target.Commit == "" {
		return fmt.Errorf("advance %s: target has no commit: %w", ns, apperrors.ErrInvalidNamespace)
	}

	exists, err := a.axArrow.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("advance %s: %w", ns, err)
	}
	if !exists {
		return fmt.Errorf("advance %s: %w", ns, apperrors.ErrNotFound)
	}

	m, raw, filename, err := a.heldOrServedAt(ctx, ns, target)
	if err != nil {
		return fmt.Errorf("advance %s: %w", ns, apperrors.FromResolve(err))
	}
	if err := a.checkBrought(ctx, ns, m); err != nil {
		return fmt.Errorf("advance: %w", err)
	}

	if err := a.replaceCachedManifest(ctx, ns, cacheableAt(m, raw, filename, target)); err != nil {
		return fmt.Errorf("advance %s: %w", ns, err)
	}

	command := advanceTo(ns, m, domain.Resolved{Ref: target.Ref, Commit: target.Commit, Fingerprint: target.Commit})
	command.KeepNewerAvailable = true
	return mapSendErr("advance", ns, a.sendRetryingConflicts(ctx, command))
}

func (a *advancer) Adopt(
	ctx context.Context,
	ns domain.Namespace,
	kind domain.SelectorKind,
	resolved domain.Resolved,
	raw []byte,
	filename string,
) error {
	if ns.Validate() != nil || ns.Ref() == "" || manifold.HasEmptyComponent(ns.Ref()) {
		return fmt.Errorf("adopt %s: %w", ns, apperrors.ErrInvalidNamespace)
	}
	if filename == "" {
		return fmt.Errorf("adopt %s: manifest has no filename: %w", ns, apperrors.ErrInvalidManifest)
	}

	m, err := a.manifold.ParseArrow(raw)
	if err != nil {
		return fmt.Errorf("adopt %s: %w: %w", ns, apperrors.ErrInvalidManifest, err)
	}
	cache := cacheableAt(m, raw, filename, domain.Available{Ref: resolved.Ref, Commit: resolved.Commit})

	exists, err := a.axArrow.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("adopt %s: %w", ns, err)
	}
	if !exists {
		return a.adoptNew(ctx, ns, m, kind, resolved, cache)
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

func (a *advancer) adoptNew(
	ctx context.Context,
	ns domain.Namespace,
	m *domain.Arrow,
	kind domain.SelectorKind,
	resolved domain.Resolved,
	cache vault.ManifestFile,
) error {
	if err := a.replaceCachedManifest(ctx, ns, cache); err != nil {
		return fmt.Errorf("adopt %s: %w", ns, err)
	}
	return a.sendAdopted(ctx, ns, m, kind, resolved)
}

func (a *advancer) AdoptInstalled(
	ctx context.Context,
	ns domain.Namespace,
	resolvedRef string,
) error {
	adoption, err := a.manifests.ResolveAdoption(ctx, ns, resolvedRef)
	if err != nil {
		return fmt.Errorf("adopt installed: %w", apperrors.FromResolve(err))
	}
	return a.Adopt(ctx, adoption.Identity, adoption.Kind, adoption.Resolved, adoption.Manifest, adoption.Filename)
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
	if err := a.replaceCachedManifest(ctx, ns, cache); err != nil {
		return fmt.Errorf("adopt %s: %w", ns, err)
	}
	if advance {
		command := advanceTo(ns, m, resolved)
		command.InstalledAt = adoptedAt(resolved)
		return mapSendErr("advance", ns, a.sendRetryingConflicts(ctx, command))
	}
	err := a.sendRetryingConflicts(ctx, arrowcmds.RefreshManifest{
		Namespace:  ns,
		ArrowMeta:  m.ArrowMeta,
		Variables:  m.Variables,
		Netbridge:  m.Netbridge,
		Targets:    m.Targets,
		Extends:    m.Extends,
		Extensions: m.Extensions,
		Readme:     m.Readme,
	})
	return mapSendErr("adopt", ns, err)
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
		ArrowMeta:  a.ArrowMeta,
		Variables:  a.Variables,
		Netbridge:  a.Netbridge,
		Targets:    a.Targets,
		Extends:    a.Extends,
		Extensions: a.Extensions,
		Readme:     a.Readme,
	}
}

func (a *advancer) replaceCachedManifest(
	ctx context.Context,
	ns domain.Namespace,
	file vault.ManifestFile,
) error {
	if err := a.vault.DeleteArrow(ctx, ns); err != nil {
		return fmt.Errorf("purge cached manifest: %w", err)
	}
	if len(file.Content) == 0 {
		return nil
	}
	if err := a.vault.PutArrow(ctx, ns, file); err != nil {
		return apperrors.FromCache(err)
	}
	return nil
}

func advanceTo(
	ns domain.Namespace,
	m *domain.Arrow,
	resolved domain.Resolved,
) arrowcmds.AdvanceArrow {
	return arrowcmds.AdvanceArrow{
		Namespace:  ns,
		ArrowMeta:  m.ArrowMeta,
		Variables:  m.Variables,
		Netbridge:  m.Netbridge,
		Targets:    m.Targets,
		Extends:    m.Extends,
		Extensions: m.Extensions,
		Readme:     m.Readme,
		Resolved:   resolved,
	}
}

func adoptedAt(
	resolved domain.Resolved,
) time.Time {
	if resolved.Commit == "" {
		return time.Time{}
	}
	return time.Now().UTC()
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

func (a *advancer) sendAdopted(
	ctx context.Context,
	ns domain.Namespace,
	m *domain.Arrow,
	kind domain.SelectorKind,
	resolved domain.Resolved,
) error {
	_, err := a.axArrow.SendWait(ctx, arrowcmds.AddArrow{
		Namespace:     ns,
		ArrowMeta:     m.ArrowMeta,
		Variables:     m.Variables,
		Netbridge:     m.Netbridge,
		Targets:       m.Targets,
		Extends:       m.Extends,
		Extensions:    m.Extensions,
		Readme:        m.Readme,
		DirectInstall: true,
		SelectorKind:  kind,
		Resolved:      resolved,
		InstalledAt:   adoptedAt(resolved),
	})
	if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
		return fmt.Errorf("adopt %s: %w", ns, apperrors.ErrAlreadyExists)
	}
	return mapSendErr("adopt", ns, err)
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

func cacheableAt(
	m *domain.Arrow,
	raw []byte,
	filename string,
	release domain.Available,
) vault.ManifestFile {
	file := manifest.Cacheable(m, raw, filename)
	file.Ref = release.Ref
	file.Commit = release.Commit
	return file
}

func (a *advancer) heldOrServedAt(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) (*domain.Arrow, []byte, string, error) {
	m, file, held := a.manifests.CachedAtCommit(ctx, ns, target)
	if held {
		return m, file.Content, file.Filename, nil
	}
	return a.servedAt(ctx, ns, target)
}

func (a *advancer) servedAt(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) (*domain.Arrow, []byte, string, error) {
	m, raw, filename, err := a.manifold.ResolveArrowAtCommit(ctx, ns, target.Ref, target.Commit)
	if err == nil {
		return m, raw, filename, nil
	}
	if errors.Is(err, manifoldresolver.ErrNotFound) {
		a.absences.RecordAbsent(ctx, ns, target)
	}
	return nil, nil, "", apperrors.FromResolve(err)
}
