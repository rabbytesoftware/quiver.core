package admission

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

type Stranding struct {
	rows     Rows
	states   States
	kinship  Kinship
	platform domain.OS
}

func NewStranding(
	rows Rows,
	states States,
	kinship Kinship,
	platform domain.OS,
) *Stranding {
	return &Stranding{rows: rows, states: states, kinship: kinship, platform: platform}
}

func (s *Stranding) RequireNoneStranded(
	ctx context.Context,
	parent domain.Namespace,
	target *domain.Arrow,
) error {
	linked, err := s.kinship.ExtensionsOf(ctx, parent)
	if err != nil {
		return err
	}
	if len(linked) == 0 {
		return nil
	}
	installed, err := s.rows.Get(ctx, parent)
	if err != nil {
		return fmt.Errorf("read %s: %w", parent, err)
	}
	current, next := *installed, *target
	current.Namespace, next.Namespace = parent, parent
	stranded := &apperrors.StrandedError{}
	for _, extension := range linked {
		problems, err := s.problemsAt(ctx, current, next, extension)
		if err != nil {
			return err
		}
		stranded = stranded.With(extension, problems)
	}
	return stranded.OrNil()
}

func (s *Stranding) problemsAt(
	ctx context.Context,
	installed domain.Arrow,
	target domain.Arrow,
	extension domain.Namespace,
) ([]extensionfit.Problem, error) {
	state, err := s.states.GetState(ctx, extension)
	if err != nil {
		return nil, fmt.Errorf("get state of %s: %w", extension, err)
	}
	if !state.StaysInstalled() {
		return nil, nil
	}
	row, err := s.rows.Get(ctx, extension)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", extension, err)
	}
	fits := len(extensionfit.ExtensionFit(installed, *row, s.platform)) == 0
	if !fits {
		return nil, nil
	}
	return extensionfit.ExtensionFit(target, *row, s.platform), nil
}
