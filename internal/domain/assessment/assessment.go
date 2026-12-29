package assessment

type Assessment struct {
	Confidence string   `yaml:"confidence"         json:"confidence"`
	Warnings   []string `yaml:"warnings,omitempty" json:"warnings,omitempty"`
}
