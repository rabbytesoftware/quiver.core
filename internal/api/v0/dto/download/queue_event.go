package download

type QueueEventDTO struct {
	Event string `json:"event" yaml:"event" enums:"queue"`
	QueueDTO
}
