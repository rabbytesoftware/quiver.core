package jobrunner

import "context"

type task struct {
	jobID string
	stop  context.CancelFunc
}

func (t *task) isFor(
	jobID string,
) bool {
	return t != nil && t.jobID == jobID
}
