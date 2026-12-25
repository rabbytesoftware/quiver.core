package answer

import (
	"context"
	"fmt"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Answer struct {
	queue    Queue
	runtime  Runtime
	awaitEnd func(
		ctx context.Context,
		jobID string,
	) (isRecorded bool, err error)
}

func New(
	queue Queue,
	runtime Runtime,
	awaitEnd func(
		ctx context.Context,
		jobID string,
	) (isRecorded bool, err error),
) *Answer {
	return &Answer{queue: queue, runtime: runtime, awaitEnd: awaitEnd}
}

func (a *Answer) To(
	ctx context.Context,
	asked downloadjob.Job,
) (job downloadjob.Job, found bool, err error) {
	current, found, err := a.queue.Find(ctx, asked.Namespace)
	if err != nil || !found {
		return downloadjob.Job{}, false, err
	}
	if isTheSame(current, asked) {
		return current, true, nil
	}
	if current.Verb == downloadjob.VerbSwitch || asked.Verb == downloadjob.VerbSwitch {
		return downloadjob.Job{}, false, apperrors.NewStateViolation(string(asked.Verb), WaitingFor(current))
	}
	return a.unlessItIsOver(ctx, current, asked)
}

func isTheSame(
	current downloadjob.Job,
	asked downloadjob.Job,
) bool {
	return current.Verb == asked.Verb && strings.EqualFold(current.SwitchTo.String(), asked.SwitchTo.String())
}

func (a *Answer) unlessItIsOver(
	ctx context.Context,
	current downloadjob.Job,
	asked downloadjob.Job,
) (job downloadjob.Job, found bool, err error) {
	rt, err := a.runtime.GetRuntime(ctx, current.Namespace)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("get runtime of %s: %w", current.Namespace, err)
	}
	if hasRun(rt, current) {
		return a.onceItIsRecorded(ctx, current, asked)
	}
	addsWhatIsMissing := current.Verb == downloadjob.VerbInstall && rt != nil && rt.State.IsInstalled()
	if addsWhatIsMissing {
		return downloadjob.Job{}, false, apperrors.NewStateViolation(string(asked.Verb), WaitingFor(current))
	}
	return current, true, nil
}

func hasRun(
	rt *domainRuntime.ArrowRuntime,
	job downloadjob.Job,
) bool {
	isAtWork := job.Stage == downloadjob.StageInstalling
	return isAtWork && rt != nil && rt.LastJobReturn != nil && rt.LastJobReturn.JobID == job.ID
}

func (a *Answer) onceItIsRecorded(
	ctx context.Context,
	current downloadjob.Job,
	asked downloadjob.Job,
) (job downloadjob.Job, found bool, err error) {
	isRecorded, err := a.awaitEnd(ctx, current.ID)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("wait for the end of its %s: %w", current.Verb, err)
	}
	if !isRecorded {
		return downloadjob.Job{}, false, apperrors.NewStateViolation(string(asked.Verb), WaitingFor(current))
	}
	return a.To(ctx, asked)
}

func WaitingFor(
	job downloadjob.Job,
) string {
	if job.SwitchTo == "" {
		return "waiting for its " + string(job.Verb)
	}
	return "waiting for its switch to " + job.SwitchTo.Ref()
}
