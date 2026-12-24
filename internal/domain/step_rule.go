package domain

type StepRule struct {
	Fetch []string `yaml:"fetch" json:"fetch,omitempty"`
	Run   []string `yaml:"run"   json:"run,omitempty"`
}
