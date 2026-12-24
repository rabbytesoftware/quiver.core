package prefetch

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Prefetch interface {
	Fetch(
		ctx context.Context,
		order domainRuntime.RunOrder,
		report func(progress downloadjob.Progress),
	) error
	FetchSize(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) (downloadjob.Size, error)
}

type prefetch struct {
	assembler assembler.Assembler
	wizard    wizardPkg.Wizard
}

func New(
	asm assembler.Assembler,
	w wizardPkg.Wizard,
) Prefetch {
	return &prefetch{assembler: asm, wizard: w}
}

func (p *prefetch) Fetch(
	ctx context.Context,
	order domainRuntime.RunOrder,
	report func(progress downloadjob.Progress),
) error {
	request, err := p.requestOf(ctx, order)
	if err != nil {
		return fmt.Errorf("fetch: %w", err)
	}
	return fetchFailure(p.wizard.Fetch(ctx, request, report))
}

func (p *prefetch) FetchSize(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (downloadjob.Size, error) {
	request, err := p.requestOf(ctx, order)
	if err != nil {
		return downloadjob.Size{}, fmt.Errorf("fetch size: %w", err)
	}
	return p.wizard.FetchSize(ctx, request)
}

func (p *prefetch) requestOf(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (wizardPkg.RunRequest, error) {
	resolved, err := p.assembler.Assemble(
		ctx,
		order.Namespace,
		order.Method,
		order.Variables,
		assembler.WithManifest(order.Manifest),
		assembler.WithTargetRef(order.TargetRef),
		assembler.ClaimingNothing(),
	)
	if err != nil {
		return wizardPkg.RunRequest{}, err
	}
	return wizardPkg.RunRequest{
		Namespace: order.Namespace,
		Method:    order.Method,
		Steps:     resolved.Steps,
		Variables: resolved.Variables,
		WorkDir:   resolved.WorkDir,
		Holding:   order.Holding,
	}, nil
}

func fetchFailure(
	err error,
) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	failed, ok := errors.AsType[*wizardPkg.FetchError](err)
	if !ok {
		return err
	}
	if errors.Is(err, wizardPkg.ErrChecksumMismatch) {
		return apperrors.NewFileError(apperrors.ErrChecksumMismatch, failed.URL, failed.Err)
	}
	return apperrors.NewFileError(apperrors.ErrDownloadFailed, failed.URL, failed.Err)
}
