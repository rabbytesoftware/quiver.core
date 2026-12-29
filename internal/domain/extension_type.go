package domain

type ExtensionType struct {
	Key    string              `yaml:"key"    json:"key"`
	Label  string              `yaml:"label"  json:"label"`
	Plural string              `yaml:"plural" json:"plural"`
	Rules  map[string]StepRule `yaml:"rules"  json:"rules"`
	Allow  []string            `yaml:"allow"  json:"allow,omitempty"`
}

func (t ExtensionType) RuleFor(
	method string,
) (rule StepRule, listed bool) {
	rule, listed = t.Rules[method]
	if listed || method != "update" {
		return rule, listed
	}
	rule, listed = t.Rules["install"]
	return rule, listed
}
