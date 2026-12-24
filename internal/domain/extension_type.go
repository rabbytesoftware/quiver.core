package domain

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
)

const (
	RuleInstall       = "install"
	RuleUpdate        = "update"
	RuleUninstall     = "uninstall"
	RuleExecute       = "execute"
	RuleStop          = "stop"
	RuleCustomMethods = "methods"
)

type ExtensionType struct {
	Key    string                `yaml:"key"    json:"key"`
	Label  string                `yaml:"label"  json:"label"`
	Plural string                `yaml:"plural" json:"plural"`
	Rules  map[string]StepRule   `yaml:"rules"  json:"rules"`
	Allow  []allowance.Allowance `yaml:"allow"  json:"allow,omitempty"`
}

func (t ExtensionType) RuleFor(
	method string,
) (rule StepRule, listed bool) {
	rule, listed = t.Rules[method]
	if listed || method != RuleUpdate {
		return rule, listed
	}
	rule, listed = t.Rules[RuleInstall]
	return rule, listed
}

func (t ExtensionType) Allows(
	wanted allowance.Allowance,
) bool {
	return slices.Contains(t.Allow, wanted)
}
