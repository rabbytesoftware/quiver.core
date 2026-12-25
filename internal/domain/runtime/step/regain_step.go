package step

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
