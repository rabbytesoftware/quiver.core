package dto

const DownloadProgressEvent = "progress"

type DownloadProgressDTO struct {
	Event      string `json:"event" yaml:"event" enums:"progress"`
	JobID      string `json:"job_id" yaml:"job_id"`
	Received   int64  `json:"received" yaml:"received"`
	Total      *int64 `json:"total" yaml:"total" extensions:"x-nullable"`
	Rate       int64  `json:"rate" yaml:"rate"`
	ETASeconds *int64 `json:"eta_seconds" yaml:"eta_seconds" extensions:"x-nullable"`
}
