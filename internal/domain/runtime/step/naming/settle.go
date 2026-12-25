package naming

import "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"

const StepTypeSettle step.StepType = "settle"

type Settle struct{}

func (Settle) Type() step.StepType {
	return StepTypeSettle
}

func (Settle) Title() string {
	return "Settle the exposed names"
}

func (Settle) ExitOnFailure() bool {
	return true
}

func (s Settle) Resolve(
	string,
) step.Step {
	return s
}
