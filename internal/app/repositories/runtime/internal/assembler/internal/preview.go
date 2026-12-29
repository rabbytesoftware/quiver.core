package assemblerinternal

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func (r *resolver) Preview(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
	method string,
	steps []domainStep.Step,
	userVars map[string]string,
) (map[string]string, error) {
	err := r.checkNumbers(ctx, ns, arrow, userVars)
	if err != nil {
		return nil, err
	}
	return r.claimingNothing().Resolve(ctx, ns, arrow, method, steps, userVars)
}

func (r *resolver) checkNumbers(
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
	err = r.nb.CheckNumbers(ctx, ns.String(), requests)
	taken, isTaken := errors.AsType[*netbridge.PortTakenError](err)
	if isTaken {
		return fmt.Errorf("check ports: %w", refusalOf(taken))
	}
	if err != nil {
		return fmt.Errorf("check ports: %w", err)
	}
	return nil
}

func (r *resolver) claimingNothing() *resolver {
	preview := *r
	preview.nb = &plannedPorts{held: r.nb}
	preview.surfaces = nil
	return &preview
}
