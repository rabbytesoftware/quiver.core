package dto

const DownloadQueueEvent = "queue"

type DownloadQueueDTO struct {
	Paused bool             `json:"paused" yaml:"paused"`
	Jobs   []DownloadJobDTO `json:"jobs" yaml:"jobs"`
}

type DownloadQueueEventDTO struct {
	Event string `json:"event" yaml:"event" enums:"queue"`
	DownloadQueueDTO
}
