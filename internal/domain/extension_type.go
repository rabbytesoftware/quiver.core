package domain

type ExtensionType struct {
	Key    string              `yaml:"key"    json:"key"`
	Label  string              `yaml:"label"  json:"label"`
	Plural string              `yaml:"plural" json:"plural"`
	Rules  map[string]StepRule `yaml:"rules"  json:"rules"`
	Allow  []string            `yaml:"allow"  json:"allow,omitempty"`
}
