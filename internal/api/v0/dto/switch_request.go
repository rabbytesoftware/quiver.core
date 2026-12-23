package dto

type SwitchRequestDTO struct {
	Selector  string            `json:"selector" yaml:"selector"`
	Variables map[string]string `json:"variables" yaml:"variables"`
}
