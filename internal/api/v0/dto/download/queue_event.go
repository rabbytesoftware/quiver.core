package download

import "github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"

type QueueEventDTO struct {
	Event string `json:"event" yaml:"event" enums:"queue"`
	QueueDTO
}

const QueueEvent = "queue"

func QueueEventDTOFrom(
	queue downloadjob.Queue,
) QueueEventDTO {
	return QueueEventDTO{Event: QueueEvent, QueueDTO: QueueDTOFrom(queue)}
}
