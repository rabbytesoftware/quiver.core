package output

const (
	EventText  = "output"
	EventEnded = "ended"
)

type EventDTO struct {
	Event       string  `json:"event" yaml:"event" enums:"output,ended"`
	Method      string  `json:"method" yaml:"method"`
	ExecutionID string  `json:"execution_id" yaml:"execution_id"`
	Text        *string `json:"text,omitempty" yaml:"text,omitempty"`
}
