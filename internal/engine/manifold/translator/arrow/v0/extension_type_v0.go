package v0

type extensionTypeV0 struct {
	Label  string                `yaml:"label"`
	Plural string                `yaml:"plural"`
	Allow  []string              `yaml:"allow"`
	Rules  map[string]stepRuleV0 `yaml:",inline"`
}
