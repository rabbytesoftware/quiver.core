package runtimeinternal

import (
	"context"
	"errors"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/heritage"

	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Hooks interface {
	heritage.Inheriting

	OnRuntimeEnded(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeEndedDurable(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeBegun(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeRecovered(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeDetached(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimePIDRecorded(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeSurfaceSet(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeOutdated(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeOutdatedCleared(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimeStepAdvanced(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnRuntimePreinstalled(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
	OnSideChanged(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
}

type hooks struct {
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
}

func NewHooks(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) Hooks {
	return &hooks{axRuntime: axRuntime}
}

func (h *hooks) OnRuntimeEnded(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	_, err := h.axRuntime.Subscribe(asynx.Topic("runtime.ended.*"), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		fn(ctx, evt.Aggregate)
	})
	return err
}

func (h *hooks) OnRuntimeEndedDurable(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.ended.*", fn)
}

func (h *hooks) OnRuntimeBegun(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.begun.*", fn)
}

func (h *hooks) OnRuntimeRecovered(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.recovered.*", fn)
}

func (h *hooks) OnRuntimeDetached(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.detached.*", fn)
}

func (h *hooks) OnRuntimePIDRecorded(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.pid_recorded.*", fn)
}

func (h *hooks) OnRuntimeSurfaceSet(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.surface_set.*", fn)
}

func (h *hooks) OnRuntimeOutdated(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.outdated.*", fn)
}

func (h *hooks) OnRuntimeOutdatedCleared(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.outdated_cleared.*", fn)
}

func (h *hooks) OnRuntimeStepAdvanced(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.step_advanced.*", fn)
}

func (h *hooks) OnRuntimePreinstalled(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.preinstalled.*", fn)
}

func (h *hooks) OnRuntimeInherited(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return h.onDurable("runtime.inherited.*", fn)
}

func (h *hooks) OnSideChanged(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return errors.Join(
		h.onDurable("runtime.side_begun.*", fn),
		h.onDurable("runtime.side_advanced.*", fn),
		h.onDurable("runtime.side_ended.*", fn),
	)
}

func (h *hooks) onDurable(
	topic string,
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	return bind.OnEvent(h.axRuntime, asynx.Topic(topic), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) error {
		fn(ctx, evt.Aggregate)
		return nil
	})
}
