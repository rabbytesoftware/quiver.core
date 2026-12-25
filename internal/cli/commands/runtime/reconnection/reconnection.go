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
	Version(
		ctx context.Context,
		arrow string,
	) (string, error)
}

type reconnection struct {
	core    Core
	subject string
	arrow   string
	follow  func(
		ctx context.Context,
		queues <-chan download.QueueEventDTO,
	) (download.JobDTO, error)
	hasLost func(
		err error,
	) bool
	show func(
		name string,
		state component.StepState,
	)
}

func New(
	core Core,
	subject string,
	arrow string,
	follow func(
		ctx context.Context,
		queues <-chan download.QueueEventDTO,
	) (download.JobDTO, error),
	hasLost func(
		err error,
	) bool,
	show func(
		name string,
		state component.StepState,
	),
) Reconnection {
	return &reconnection{core: core, subject: subject, arrow: arrow, follow: follow, hasLost: hasLost, show: show}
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
			return job, r.withVersion(ctx, err)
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
	for pause(waiting) {
		if r.core.Health(waiting) == nil {
			return nil
		}
	}
	return r.lost(ctx)
}

func pause(
	ctx context.Context,
) (goesOn bool) {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(askingAgain):
		return true
	}
}

func (r *reconnection) lost(
	ctx context.Context,
) error {
	return cmp.Or(ctx.Err(), fmt.Errorf("%s: %w", r.subject, errLost))
}

func (r *reconnection) withVersion(
	ctx context.Context,
	failure error,
) error {
	if failure == nil || ctx.Err() != nil {
		return failure
	}
	version, err := r.Version(ctx, r.arrow)
	if err != nil {
		return errors.Join(failure, err)
	}
	return fmt.Errorf("%w; %s is at %s", failure, r.arrow, version)
}

func (r *reconnection) Version(
	ctx context.Context,
	arrow string,
) (string, error) {
	detail, err := r.core.GetArrow(ctx, arrow)
	if err != nil {
		return "", fmt.Errorf("which version %s is at: %w", arrow, err)
	}
	return detail.ResolvedRef, nil
}
