package naming

import "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"

const StepTypeYield step.StepType = "yield"

type Yield struct{}

func (Yield) Type() step.StepType {
	return StepTypeYield
}

func (Yield) Title() string {
	return "Set the exposed names aside"
}

func (Yield) ExitOnFailure() bool {
	return true
}

func (y Yield) Resolve(
	string,
) step.Step {
	return y
}
