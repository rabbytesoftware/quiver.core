package output

import (
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	EventOutput = "output"
	EventEnded  = "ended"
)

type DTO struct {
	Method      string `json:"method" yaml:"method"`
	ExecutionID string `json:"execution_id,omitempty" yaml:"execution_id,omitempty"`
	Text        string `json:"text" yaml:"text"`
	Next        int64  `json:"next" yaml:"next"`
	Reset       bool   `json:"reset" yaml:"reset"`
	Running     bool   `json:"running" yaml:"running"`
}

type EventDTO struct {
	Event string `json:"event" yaml:"event" enums:"output,ended"`
	Text  string `json:"text,omitempty" yaml:"text,omitempty"`
	Next  int64  `json:"next,omitempty" yaml:"next,omitempty"`
	Reset bool   `json:"reset,omitempty" yaml:"reset,omitempty"`
}

func DTOFrom(
	method string,
	o domainRuntime.Output,
) DTO {
	return DTO{Method: method, ExecutionID: o.ExecutionID, Text: o.Text, Next: o.Next, Reset: o.Reset, Running: o.Running}
}

func EventDTOFrom(
	o domainRuntime.Output,
) EventDTO {
	return EventDTO{Event: EventOutput, Text: o.Text, Next: o.Next, Reset: o.Reset}
}
