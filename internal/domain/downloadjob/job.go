package downloadjob

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Job struct {
	ID         string             `json:"id" yaml:"id"`
	Namespace  domain.Namespace   `json:"namespace" yaml:"namespace"`
	Verb       Verb               `json:"verb" yaml:"verb"`
	Target     domain.Available   `json:"target" yaml:"target"`
	SwitchTo   domain.Namespace   `json:"switchTo,omitempty" yaml:"switchTo,omitempty"`
	Stepped    bool               `json:"stepped,omitempty" yaml:"stepped,omitempty"`
	WaitingFor domain.Namespace   `json:"waitingFor,omitempty" yaml:"waitingFor,omitempty"`
	Needed     bool               `json:"needed,omitempty" yaml:"needed,omitempty"`
	Variables  map[string]string  `json:"variables,omitempty" yaml:"variables,omitempty"`
	Holding    string             `json:"holding" yaml:"holding"`
	Stage      Stage              `json:"stage" yaml:"stage"`
	Files      int                `json:"files" yaml:"files"`
	Received   int64              `json:"received" yaml:"received"`
	Total      *int64             `json:"total,omitempty" yaml:"total,omitempty"`
	Retired    []domain.Namespace `json:"retired,omitempty" yaml:"retired,omitempty"`
	QueuedAt   time.Time          `json:"queuedAt" yaml:"queuedAt"`
	FinishedAt time.Time          `json:"finishedAt,omitzero" yaml:"finishedAt,omitempty"`
	Reason     *Ending            `json:"reason,omitempty" yaml:"reason,omitempty"`
	Ending     *Ending            `json:"ending,omitempty" yaml:"ending,omitempty"`
}

func (j Job) Names() []domain.Namespace {
	if j.SwitchTo == "" {
		return []domain.Namespace{j.Namespace}
	}
	return []domain.Namespace{j.Namespace, j.SwitchTo}
}

func (j Job) Measured(
	progress Progress,
) Job {
	j.Files, j.Received, j.Total = progress.Files, progress.Received, progress.Total
	return j
}
