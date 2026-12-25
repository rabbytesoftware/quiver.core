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

type RegainStep struct {
	BasicStep
	From []string `json:"from"`
}

func NewRegainStep(
	from []string,
) RegainStep {
	return RegainStep{BasicStep: newBasicStep(StepTypeRegain, "Take the exposed names back", true), From: from}
}

func (s RegainStep) Resolve(
	string,
) Step {
	return s
}
