package assemblerinternal

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func (v *variables) Check(
	ctx context.Context,
	arrow *domain.Arrow,
	steps []domainStep.Step,
	userVars map[string]string,
) error {
	err := v.checkNumbers(ctx, arrow, userVars)
	if err != nil {
		return err
	}
	return requireReferenced(asked(arrow), steps, userVars)
}

func (v *variables) checkNumbers(
	ctx context.Context,
	arrow *domain.Arrow,
	userVars map[string]string,
) error {
	given := slices.DeleteFunc(slices.Clone(arrow.Netbridge), func(port netbridge.PortDef) bool {
		return userVars[port.Name] == ""
	})
	requests, err := requestsFor(given, nil, userVars)
	if err != nil || len(requests) == 0 {
		return err
	}
	err = v.nb.CheckNumbers(ctx, arrow.Namespace.String(), requests)
	taken, isTaken := errors.AsType[*netbridge.PortTakenError](err)
	if isTaken {
		return fmt.Errorf("check ports: %w", apperrors.NewPortTaken(taken.Name, taken.Number))
	}
	if err != nil {
		return fmt.Errorf("check ports: %w", err)
	}
	return nil
}

func asked(
	arrow *domain.Arrow,
) []domain.Variable {
	return slices.DeleteFunc(slices.Clone(arrow.Variables), func(declared domain.Variable) bool {
		return isComputed(declared.Name) || declaresPort(arrow, declared.Name)
	})
}
