package v0

type extensionTypeV0 struct {
	Label     string      `yaml:"label"`
	Plural    string      `yaml:"plural"`
	Install   *stepRuleV0 `yaml:"install"`
	Update    *stepRuleV0 `yaml:"update"`
	Uninstall *stepRuleV0 `yaml:"uninstall"`
	Execute   *stepRuleV0 `yaml:"execute"`
	Stop      *stepRuleV0 `yaml:"stop"`
	Methods   *stepRuleV0 `yaml:"methods"`
	Allow     []string    `yaml:"allow"`
}
