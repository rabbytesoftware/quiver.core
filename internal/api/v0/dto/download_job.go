package dto

import "time"

type DownloadJobDTO struct {
	ID         string              `json:"id" yaml:"id"`
	Namespace  string              `json:"namespace" yaml:"namespace"`
	Verb       string              `json:"verb" yaml:"verb" enums:"install,update,switch"`
	TargetRef  string              `json:"target_ref" yaml:"target_ref"`
	SwitchTo   string              `json:"switch_to,omitempty" yaml:"switch_to,omitempty"`
	Stage      string              `json:"stage" yaml:"stage" enums:"queued,downloading,installing,done,failed,cancelled"`
	Position   *int                `json:"position" yaml:"position" extensions:"x-nullable"`
	Files      int                 `json:"files" yaml:"files"`
	Received   int64               `json:"received" yaml:"received"`
	Total      *int64              `json:"total" yaml:"total" extensions:"x-nullable"`
	QueuedAt   time.Time           `json:"queued_at" yaml:"queued_at"`
	FinishedAt *time.Time          `json:"finished_at,omitempty" yaml:"finished_at,omitempty"`
	Failure    *DownloadFailureDTO `json:"failure,omitempty" yaml:"failure,omitempty"`
}

type DownloadFailureDTO struct {
	Code    string         `json:"code" yaml:"code"`
	Message string         `json:"message" yaml:"message"`
	Detail  map[string]any `json:"detail,omitempty" yaml:"detail,omitempty"`
}
