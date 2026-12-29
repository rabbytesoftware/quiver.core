package parentfolder

import (
	"context"
	"errors"
	"fmt"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type ParentOfFn func(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, isPlaced bool, err error)

type ParentFolder interface {
	Of(
		ctx context.Context,
		extension domain.Arrow,
		leaves bool,
	) (string, error)
}

type parentFolder struct {
	parentOf ParentOfFn
	getArrow func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
	vault     vault.Vault
	os        domain.OS
}

func New(
	parentOf ParentOfFn,
	getArrow func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error),
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	v vault.Vault,
	os domain.OS,
) ParentFolder {
	return &parentFolder{parentOf: parentOf, getArrow: getArrow, axRuntime: axRuntime, vault: v, os: os}
}

func (p *parentFolder) Of(
	ctx context.Context,
	extension domain.Arrow,
	leaves bool,
) (string, error) {
	parent, isPlaced, err := p.parentOf(ctx, extension.Namespace)
	if err != nil {
		return "", err
	}
	if !leaves {
		err = p.requireAccepted(ctx, extension, parent, isPlaced)
	}
	if err != nil || !isPlaced {
		return "", err
	}
	folder, err := p.vault.WorkDir(ctx, parent)
	if err != nil {
		return "", fmt.Errorf("folder of %s: %w", parent, err)
	}
	return folder, nil
}

func (p *parentFolder) requireAccepted(
	ctx context.Context,
	extension domain.Arrow,
	parent domain.Namespace,
	isPlaced bool,
) error {
	if !isPlaced {
		return missing(extension.Extends.Arrow)
	}
	runtime, err := p.axRuntime.Get(ctx, parent.String())
	if err != nil && !errors.Is(err, asynxModels.ErrNotFound) {
		return fmt.Errorf("state of %s: %w", parent, err)
	}
	if !runtime.State.TakesExtensions() {
		return missing(parent)
	}
	version, err := p.getArrow(ctx, parent)
	if err != nil {
		return fmt.Errorf("read %s: %w", parent, err)
	}
	return apperrors.FromExtensionFit(
		extension.Namespace,
		manifold.ExtensionFit([]domain.Arrow{*version}, parent.BareNamespace(), extension, p.os),
	)
}

func missing(
	parent domain.Namespace,
) error {
	return apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{parent})
}
