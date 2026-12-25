package reconnection

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
)

const (
	returnsWithin = 4 * time.Minute
	askingAgain   = 500 * time.Millisecond
	mostReturns   = 5
	returnStep    = "wait for Core to answer again"
)

var errLost = errors.New("the connection to Core was lost: how it went is unknown, and it may have gone on")

type Reconnection interface {
	UntilItEnds(
		ctx context.Context,
	) (download.JobDTO, error)
}

type reconnection struct {
	core    Core
	subject string
	follow  func(
		ctx context.Context,
		queues <-chan download.QueueEventDTO,
	) (download.JobDTO, error)
	hasLost func(
		err error,
	) bool
	pause func(
		ctx context.Context,
		length time.Duration,
	) bool
	show func(
		name string,
		state component.StepState,
	)
}

func New(
	core Core,
	subject string,
	follow func(
		ctx context.Context,
		queues <-chan download.QueueEventDTO,
	) (download.JobDTO, error),
	hasLost func(
		err error,
	) bool,
	pause func(
		ctx context.Context,
		length time.Duration,
	) bool,
	show func(
		name string,
		state component.StepState,
	),
) Reconnection {
	return &reconnection{core: core, subject: subject, follow: follow, hasLost: hasLost, pause: pause, show: show}
}

func (r *reconnection) UntilItEnds(
	ctx context.Context,
) (download.JobDTO, error) {
	for range mostReturns {
		if err := r.awaitCore(ctx); err != nil {
			return download.JobDTO{}, err
		}
		queues, err := r.core.SubscribeDownloads(ctx)
		if err != nil {
			continue
		}
		job, err := r.follow(ctx, queues)
		if !r.hasLost(err) {
			return job, err
		}
	}
	return download.JobDTO{}, r.lost(ctx)
}

func (r *reconnection) awaitCore(
	ctx context.Context,
) error {
	r.show(returnStep, component.StepRunning)
	if err := r.untilItAnswers(ctx); err != nil {
		return err
	}
	r.show(returnStep, component.StepDone)
	return nil
}

func (r *reconnection) untilItAnswers(
	ctx context.Context,
) error {
	waiting, stop := context.WithTimeout(ctx, returnsWithin)
	defer stop()
	for r.pause(waiting, askingAgain) {
		if r.core.Health(waiting) == nil {
			return nil
		}
	}
	return r.lost(ctx)
}

func (r *reconnection) lost(
	ctx context.Context,
) error {
	return cmp.Or(ctx.Err(), fmt.Errorf("%s: %w", r.subject, errLost))
}
