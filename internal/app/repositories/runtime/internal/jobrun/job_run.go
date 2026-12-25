package jobrun

import "context"

type jobRun struct {
	jobID  string
	cancel func()
	over   chan struct{}
}

func (r jobRun) wait(
	ctx context.Context,
) error {
	select {
	case <-r.over:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
