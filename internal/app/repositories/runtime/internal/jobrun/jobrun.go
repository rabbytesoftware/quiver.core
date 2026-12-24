package jobrun

import (
	"context"
	"fmt"
	"maps"
	"sync"
)

type JobRuns interface {
	Begin(
		ctx context.Context,
		jobID string,
	) (run context.Context, over func())
	End(
		ctx context.Context,
		jobID string,
	) error
}

type jobRuns struct {
	mu    sync.Mutex
	next  int
	runs  map[int]jobRun
	ended map[string]bool
}

func New() JobRuns {
	return &jobRuns{runs: map[int]jobRun{}, ended: map[string]bool{}}
}

func (j *jobRuns) Begin(
	ctx context.Context,
	jobID string,
) (run context.Context, over func()) {
	if jobID == "" {
		return ctx, func() {}
	}
	run, cancel := context.WithCancel(ctx)
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.ended[jobID] {
		cancel()
	}
	j.next++
	number, isOver := j.next, make(chan struct{})
	j.runs[number] = jobRun{jobID: jobID, cancel: cancel, over: isOver}
	return run, sync.OnceFunc(func() { j.leave(number) })
}

func (j *jobRuns) leave(
	number int,
) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.runs[number].cancel()
	close(j.runs[number].over)
	delete(j.runs, number)
}

func (j *jobRuns) End(
	ctx context.Context,
	jobID string,
) error {
	for _, run := range j.cancel(jobID) {
		if err := run.wait(ctx); err != nil {
			return fmt.Errorf("end the runs of job %s: %w", jobID, err)
		}
	}
	return nil
}

func (j *jobRuns) cancel(
	jobID string,
) map[int]jobRun {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.ended[jobID] = true
	runs := maps.Clone(j.runs)
	maps.DeleteFunc(runs, func(_ int, run jobRun) bool { return run.jobID != jobID })
	for _, run := range runs {
		run.cancel()
	}
	return runs
}
