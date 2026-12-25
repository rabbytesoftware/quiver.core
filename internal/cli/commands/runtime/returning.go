package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runtime/internal/progress"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
)

const (
	returnsWithin = 4 * time.Minute
	askingAgain   = 500 * time.Millisecond
	mostReturns   = 5
	returnStep    = "wait for Core to answer again"
	connection    = "the connection to Core was lost: how it went is unknown, and it may have gone on"
)

type returning struct {
	core returningCore
	job  followedJob
	ns   string
}

func (r returning) untilItEnds(
	ctx context.Context,
	show progress.Show,
) (download.JobDTO, error) {
	for range mostReturns {
		if err := r.awaitCore(ctx, show); err != nil {
			return download.JobDTO{}, err
		}
		job, err := r.followAgain(ctx, show)
		if !r.job.hasLost(err) {
			return job, r.withVersion(ctx, err)
		}
	}
	return download.JobDTO{}, r.lost()
}

func (r returning) followAgain(
	ctx context.Context,
	show progress.Show,
) (download.JobDTO, error) {
	queues, err := r.core.SubscribeDownloads(ctx)
	if err != nil {
		return download.JobDTO{}, r.job.lost(ctx)
	}
	job := r.job
	job.queues = queues
	return job.untilItEnds(ctx, show)
}

func (r returning) awaitCore(
	ctx context.Context,
	show progress.Show,
) error {
	show(returnStep, component.StepRunning)
	waiting, stop := context.WithTimeout(ctx, returnsWithin)
	defer stop()
	silence := errors.New(connection)
	for silence != nil && r.pause(waiting) {
		silence = r.core.Health(waiting)
	}
	if silence != nil {
		return cmp.Or(ctx.Err(), r.lost())
	}
	show(returnStep, component.StepDone)
	return nil
}

func (r returning) pause(
	ctx context.Context,
) (goesOn bool) {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(askingAgain):
		return true
	}
}

func (r returning) lost() error {
	return jobError{subject: r.job.subject, message: connection}
}

func (r returning) withVersion(
	ctx context.Context,
	failure error,
) error {
	if failure == nil || ctx.Err() != nil {
		return failure
	}
	version, err := r.version(ctx)
	if err != nil {
		return errors.Join(failure, err)
	}
	return fmt.Errorf("%w; %s is at %s", failure, r.ns, version)
}

func (r returning) version(
	ctx context.Context,
) (string, error) {
	arrow, err := r.core.GetArrow(ctx, r.ns)
	if err != nil {
		return "", fmt.Errorf("which version %s is at: %w", r.ns, err)
	}
	return arrow.ResolvedRef, nil
}
