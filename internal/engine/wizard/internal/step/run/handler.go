package run

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/sighting"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

var ErrNonZeroExit = errors.New("run: process exited with non-zero code")

// ErrNoWorkDir means a run step was asked to start without a workdir: it
// would run in the daemon's own working directory, so it never starts.
var ErrNoWorkDir = errors.New("run: no workdir")

type handler struct {
	rt runtime.Runtime
}

func NewHandler(
	rt runtime.Runtime,
) wizstep.Handler[domainstep.RunStep] {
	return &handler{rt: rt}
}

func (h *handler) Execute(
	ctx context.Context,
	req wizstep.Request,
	s domainstep.RunStep,
) error {
	if req.WorkDir == "" {
		return ErrNoWorkDir
	}
	limited, err := limitOf(s.Timeout.Resolve(req.OSArch.String()))
	if err != nil {
		return err
	}

	text := textOf(req, s)

	closeSurface, err := openSurface(req, s.UI)
	if err != nil {
		return err
	}
	defer closeSurface()

	config := runtime.NewConfig([]string{text.command})
	config.ShellWrap = true
	config.WorkDir = req.WorkDir
	config.Env = text.env
	config.Output = req.Output
	config.Own = req.Own
	config.Patience = req.Patience
	config.IsApart = isPlaced(ctx, req)

	var latest domainRuntime.Process
	config.Record = func(
		process domainRuntime.Process,
	) error {
		latest = process
		return record(ctx, req, process)
	}

	stepCtx, cancel := ctx, func() {}
	config.Within = func(
		ctx context.Context,
	) context.Context {
		stepCtx, cancel = limited(ctx)
		return stepCtx
	}

	proc, err := h.rt.Start(ctx, config)
	if err != nil {
		return err
	}
	defer cancel()
	err = proc.Wait(stepCtx, func(
		process domainRuntime.Process,
	) {
		latest = process
		emit(req, models.Event{Kind: models.EventKindPID, Process: process})
	})
	if left := proc.Left(); len(left) > 0 {
		emit(req, models.Event{Kind: models.EventKindLeft, Left: left})
	}
	if err != nil {
		h.tellUnended(req, latest)
		return err
	}
	if proc.ExitCode() != 0 {
		return fmt.Errorf("%w: %d", ErrNonZeroExit, proc.ExitCode())
	}
	return nil
}

func (h *handler) tellUnended(
	req wizstep.Request,
	process domainRuntime.Process,
) {
	living := h.rt.Living(process)
	if living == nil {
		return
	}
	emit(req, models.Event{Kind: models.EventKindUnended, Process: *living})
}

func record(
	ctx context.Context,
	req wizstep.Request,
	process domainRuntime.Process,
) error {
	if req.Record != nil {
		return req.Record(ctx, process)
	}
	emit(req, models.Event{Kind: models.EventKindPID, Process: process})
	return nil
}

func isPlaced(
	ctx context.Context,
	req wizstep.Request,
) func(
	program runtime.Entry,
) bool {
	if req.Placed == nil {
		return nil
	}
	placed := sync.OnceValue(func() []string { return req.Placed(context.WithoutCancel(ctx)) })
	return func(
		program runtime.Entry,
	) bool {
		return sighting.IsFrom(program, placed())
	}
}

func limitOf(
	timeout string,
) (func(
	ctx context.Context,
) (context.Context, context.CancelFunc), error,
) {
	if timeout == "" {
		return withoutLimit, nil
	}
	length, err := time.ParseDuration(timeout)
	if err != nil {
		return nil, fmt.Errorf("invalid timeout %q: %w", timeout, err)
	}
	return func(
		ctx context.Context,
	) (context.Context, context.CancelFunc) {
		return context.WithTimeout(ctx, length)
	}, nil
}

func withoutLimit(
	ctx context.Context,
) (context.Context, context.CancelFunc) {
	return ctx, func() {}
}
