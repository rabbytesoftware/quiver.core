package downloadjob

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Queue struct {
	Paused bool
	Jobs   []Job
}

func (q Queue) Find(
	id string,
) (Job, bool) {
	at := slices.IndexFunc(q.Jobs, func(job Job) bool { return job.ID == id })
	if at < 0 {
		return Job{}, false
	}
	return q.Jobs[at], true
}

func (q Queue) Unfinished(
	ns domain.Namespace,
) (Job, bool) {
	at := slices.IndexFunc(q.Jobs, func(job Job) bool { return job.Namespace == ns && !job.Stage.Finished() })
	if at < 0 {
		return Job{}, false
	}
	return q.Jobs[at], true
}

func (q Queue) Open(
	ns domain.Namespace,
) []Job {
	return slices.DeleteFunc(slices.Clone(q.Jobs), func(job Job) bool { return job.Namespace != ns || job.Stage.Finished() })
}

func (q Queue) IsBehindAnother(
	job Job,
) bool {
	return slices.ContainsFunc(q.Open(job.Namespace), func(other Job) bool {
		return other.ID != job.ID && other.Stage == StageInstalling
	})
}

func (q Queue) Waiting() []Job {
	return q.at(Stage.Waiting)
}

func (q Queue) Finished() []Job {
	return q.at(Stage.Finished)
}

func (q Queue) at(
	matches func(Stage) bool,
) []Job {
	return slices.DeleteFunc(slices.Clone(q.Jobs), func(job Job) bool { return !matches(job.Stage) })
}

func (q Queue) Front() (Job, bool) {
	waiting := q.Waiting()
	if len(waiting) == 0 {
		return Job{}, false
	}
	return waiting[0], true
}

func (q Queue) MarshalJSON() ([]byte, error) {
	return json.Marshal(storedQueueOf(q))
}

func (q *Queue) UnmarshalJSON(
	data []byte,
) error {
	stored := storedQueue{}
	if err := json.Unmarshal(data, &stored); err != nil {
		return fmt.Errorf("read the stored queue: %w", err)
	}
	*q = stored.queue()
	return nil
}
