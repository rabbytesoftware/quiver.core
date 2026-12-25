package naming

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	stepnaming "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step/naming"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type names struct {
	starter Starter
	folders Folders
}

func New(
	starter Starter,
	folders Folders,
) Naming {
	return &names{starter: starter, folders: folders}
}

func (n *names) YieldNames(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := n.run(ctx, ns, stepnaming.Yield{}); err != nil {
		return fmt.Errorf("set the names of %s aside: %w", ns, err)
	}
	return nil
}

func (n *names) RegainNames(
	ctx context.Context,
	ns domain.Namespace,
	from []domain.Namespace,
) error {
	holders, err := n.foldersOf(from)
	if err == nil {
		err = n.run(ctx, ns, stepnaming.Regain{From: holders})
	}
	if err != nil {
		return fmt.Errorf("take the names of %s back: %w", ns, err)
	}
	return nil
}

func (n *names) SettleNames(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := n.run(ctx, ns, stepnaming.Settle{}); err != nil {
		return fmt.Errorf("settle the names of %s: %w", ns, err)
	}
	return nil
}

func (n *names) foldersOf(
	rows []domain.Namespace,
) ([]string, error) {
	folders := make([]string, len(rows))
	for i, row := range rows {
		folder, err := n.folders.WorkDirPath(row)
		if err != nil {
			return nil, err
		}
		folders[i] = folder
	}
	return folders, nil
}

func (n *names) run(
	ctx context.Context,
	ns domain.Namespace,
	only step.Step,
) (failure error) {
	folder, err := n.folders.WorkDirPath(ns)
	if err != nil {
		return err
	}
	exec := n.starter.Start(ctx, wizard.RunRequest{
		Namespace: ns, Method: domain.MethodUpdate, Steps: []step.Step{only}, WorkDir: folder,
	})
	for event := range exec.Events() {
		if event.Err == nil {
			continue
		}
		failure = event.Err
	}
	if failure == nil && exec.Outcome() != domainRuntime.ExecutionOutcomeSuccess {
		return apperrors.ErrInterrupted
	}
	return failure
}
