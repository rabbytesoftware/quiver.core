package assembler

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const anyArrow = domain.Namespace("host/owner/name")

type family struct {
	parentOf  ParentOfFn
	getArrow  GetArrowFn
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
	vault     vault.Vault
	os        domain.OS
}

func (f *family) wasExtension(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	_, linked, err := f.parentOf(ctx, ns)
	if err != nil || !linked {
		return false, err
	}
	row, err := f.getArrow(ctx, ns)
	if isNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", ns, err)
	}
	return row.Extends != nil, nil
}

func (f *family) requireFit(
	ctx context.Context,
	ns domain.Namespace,
	extension *domain.Arrow,
) error {
	parent, err := f.installedParent(ctx, ns)
	if err != nil {
		return err
	}
	if parent == nil {
		return parentMissing(extension)
	}
	problems := extensionfit.ExtensionFit(*parent, *extension, f.os)
	if len(problems) > 0 {
		return apperrors.NewExtensionNotAccepted(ns, problems)
	}
	return nil
}

func (f *family) installedParent(
	ctx context.Context,
	extension domain.Namespace,
) (*domain.Arrow, error) {
	parent, linked, err := f.parentOf(ctx, extension)
	if err != nil || !linked {
		return nil, err
	}
	runtime, err := f.axRuntime.Get(ctx, parent.String())
	if err != nil && !isNotFound(err) {
		return nil, fmt.Errorf("read the runs of %s: %w", parent, err)
	}
	if !runtime.State.IsInstalled() || runtime.State == domain.ArrowStateUninstalling {
		return nil, nil
	}
	row, err := f.getArrow(ctx, parent)
	if isNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", parent, err)
	}
	return row, nil
}

func (f *family) parentFolder(
	ctx context.Context,
	extension domain.Namespace,
) (string, error) {
	parent, linked, err := f.parentOf(ctx, extension)
	if err != nil || !linked || f.vault == nil {
		return "", err
	}
	folder, err := f.vault.WorkDirPath(ctx, parent)
	if err != nil {
		return "", fmt.Errorf("folder of %s: %w", parent, err)
	}
	return folder, nil
}

func (f *family) nameOf(
	ctx context.Context,
	folder string,
) string {
	path := filepath.ToSlash(folder)
	if f.vault == nil {
		return path
	}
	known, err := f.vault.WorkDirPath(ctx, anyArrow)
	if err != nil {
		return path
	}
	root, _ := strings.CutSuffix(filepath.ToSlash(known), string(anyArrow))
	return strings.TrimPrefix(path, root)
}

func parentMissing(
	extension *domain.Arrow,
) error {
	named := []domain.Namespace{}
	if extension.Extends != nil {
		named = append(named, extension.Extends.Arrow)
	}
	return apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, named)
}

func isNotFound(
	err error,
) bool {
	return errors.Is(err, asynxModels.ErrNotFound) || errors.Is(err, apperrors.ErrNotFound)
}
