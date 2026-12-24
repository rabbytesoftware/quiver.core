package output

import "github.com/rabbytesoftware/quiver.core/internal/app/models"

const (
	EventOutput = "output"
	EventEnded  = "ended"
)

type EventDTO struct {
	Event       string  `json:"event" yaml:"event" enums:"output,ended"`
	Method      string  `json:"method" yaml:"method"`
	ExecutionID string  `json:"execution_id" yaml:"execution_id"`
	Text        *string `json:"text,omitempty" yaml:"text,omitempty"`
}

func TextEventFrom(
	feed models.OutputFeed,
	text string,
) EventDTO {
	return EventDTO{Event: EventOutput, Method: shown(feed.Method), ExecutionID: feed.ExecutionID, Text: &text}
}

func EndedEventFrom(
	feed models.OutputFeed,
) EventDTO {
	return EventDTO{Event: EventEnded, Method: shown(feed.Method), ExecutionID: feed.ExecutionID}
}
