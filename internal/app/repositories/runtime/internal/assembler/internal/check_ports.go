package assemblerinternal

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

func (v *variables) CheckPorts(
	ctx context.Context,
	ns domain.Namespace,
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
	err = v.nb.CheckNumbers(ctx, ns.String(), requests)
	taken, isTaken := errors.AsType[*netbridge.PortTakenError](err)
	if isTaken {
		return fmt.Errorf("check ports: %w", apperrors.NewPortTaken(taken.Name, taken.Number))
	}
	if err != nil {
		return fmt.Errorf("check ports: %w", err)
	}
	return nil
}
