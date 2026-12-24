package stepreferences

import (
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const nameOpen = "${"

func StepReferences(
	steps []step.Step,
) map[string]struct{} {
	names := make(map[string]struct{})
	for _, s := range steps {
		addStep(s, names)
	}
	return names
}

func addStep(
	s step.Step,
	names map[string]struct{},
) {
	switch typed := s.(type) {
	case step.RunStep:
		addField(typed.Command, names)
	case step.FetchStep:
		addField(typed.URL, names)
		addField(typed.To, names)
		addField(typed.Checksum, names)
	case step.ExtractStep:
		addField(typed.From, names)
		addField(typed.To, names)
	case step.PortableStep:
		addField(typed.From, names)
		addField(typed.To, names)
	}
}

func addField(
	field step.Overrideable[string],
	names map[string]struct{},
) {
	addText(field.Default, names)
	for _, value := range field.OSArch {
		addText(value, names)
	}
}

func addText(
	text string,
	names map[string]struct{},
) {
	_, rest, opened := strings.Cut(text, nameOpen)
	name, after, closed := strings.Cut(rest, "}")
	if !opened || !closed {
		return
	}
	if inner := strings.LastIndex(name, nameOpen); inner >= 0 {
		name = name[inner+len(nameOpen):]
	}
	if name != "" {
		names[name] = struct{}{}
	}
	addText(after, names)
}
