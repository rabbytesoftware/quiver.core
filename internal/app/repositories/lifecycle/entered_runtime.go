package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type enteredRuntime struct {
	Runtime

	names hold.Hold
}

func (r *enteredRuntime) BeginService(
	ctx context.Context,
	ns domain.Namespace,
) error {
	leave, err := r.names.Enter("run", ns)
	if err != nil {
		return err
	}
	defer leave()
	return r.Runtime.BeginService(ctx, ns)
}

func (r *enteredRuntime) BeginStop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	leave, err := r.names.Enter("stop", ns)
	if err != nil {
		return err
	}
	defer leave()
	return r.Runtime.BeginStop(ctx, ns)
}

func (r *enteredRuntime) BeginUninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	leave, err := r.names.Enter("uninstall", ns)
	if err != nil {
		return err
	}
	defer leave()
	return r.Runtime.BeginUninstall(ctx, ns, vars)
}
