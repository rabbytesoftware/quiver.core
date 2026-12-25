package step

type YieldStep struct {
	BasicStep
}

func NewYieldStep() YieldStep {
	return YieldStep{BasicStep: newBasicStep(StepTypeYield, "Set the exposed names aside", true)}
}

func (s YieldStep) Resolve(
	string,
) Step {
	return s
}
