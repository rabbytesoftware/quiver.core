package naming

import "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"

const StepTypeRegain step.StepType = "regain"

type Regain struct {
	From []string
}

func (Regain) Type() step.StepType {
	return StepTypeRegain
}

func (Regain) Title() string {
	return "Take the exposed names back"
}

func (Regain) ExitOnFailure() bool {
	return true
}

func (r Regain) Resolve(
	string,
) step.Step {
	return r
}
