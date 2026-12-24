package download

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type JobDTO struct {
	ID         string      `json:"id" yaml:"id"`
	Namespace  string      `json:"namespace" yaml:"namespace"`
	Verb       string      `json:"verb" yaml:"verb" enums:"install,update,switch"`
	TargetRef  string      `json:"target_ref" yaml:"target_ref"`
	SwitchTo   string      `json:"switch_to,omitempty" yaml:"switch_to,omitempty"`
	WaitingFor string      `json:"waiting_for,omitempty" yaml:"waiting_for,omitempty"`
	Stage      string      `json:"stage" yaml:"stage" enums:"queued,downloading,installing,done,failed,cancelled"`
	Position   *int        `json:"position" yaml:"position" extensions:"x-nullable"`
	Files      int         `json:"files" yaml:"files"`
	Received   int64       `json:"received" yaml:"received"`
	Total      *int64      `json:"total" yaml:"total" extensions:"x-nullable"`
	QueuedAt   time.Time   `json:"queued_at" yaml:"queued_at"`
	FinishedAt *time.Time  `json:"finished_at,omitempty" yaml:"finished_at,omitempty"`
	Failure    *FailureDTO `json:"failure,omitempty" yaml:"failure,omitempty"`
}

func JobDTOFrom(
	job downloadjob.Job,
	position *int,
) JobDTO {
	return JobDTO{
		ID:         job.ID,
		Namespace:  job.Namespace.String(),
		Verb:       string(job.Verb),
		TargetRef:  job.Target.Ref,
		SwitchTo:   job.SwitchTo.String(),
		WaitingFor: job.WaitingFor.String(),
		Stage:      string(job.Stage),
		Position:   position,
		Files:      job.Files,
		Received:   job.Received,
		Total:      job.Total,
		QueuedAt:   job.QueuedAt,
		FinishedAt: finishedAt(job),
		Failure:    failureOf(job),
	}
}

func finishedAt(
	job downloadjob.Job,
) *time.Time {
	if job.FinishedAt.IsZero() {
		return nil
	}
	return &job.FinishedAt
}

func failureOf(
	job downloadjob.Job,
) *FailureDTO {
	if job.Stage != downloadjob.StageFailed || job.Ending == nil {
		return nil
	}
	return &FailureDTO{Code: job.Ending.Code, Message: job.Ending.Message, Detail: job.Ending.Detail}
}
