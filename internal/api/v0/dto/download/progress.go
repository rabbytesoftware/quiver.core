package download

import "github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"

type ProgressDTO struct {
	Event      string `json:"event" yaml:"event" enums:"progress"`
	JobID      string `json:"job_id" yaml:"job_id"`
	Received   int64  `json:"received" yaml:"received"`
	Total      *int64 `json:"total" yaml:"total" extensions:"x-nullable"`
	Rate       int64  `json:"rate" yaml:"rate"`
	ETASeconds *int64 `json:"eta_seconds" yaml:"eta_seconds" extensions:"x-nullable"`
}

const progressEvent = "progress"

func ProgressDTOFrom(
	jobID string,
	progress downloadjob.Progress,
) ProgressDTO {
	return ProgressDTO{
		Event:      progressEvent,
		JobID:      jobID,
		Received:   progress.Received,
		Total:      progress.Total,
		Rate:       progress.Rate,
		ETASeconds: progress.ETASeconds,
	}
}
