package assembler

import domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"

type filling struct {
	steps   []domainStep.Step
	vars    map[string]string
	leftOut []LeftOutStep
}
