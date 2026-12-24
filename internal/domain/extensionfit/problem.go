package extensionfit

const (
	RuleOtherParent            = "other_parent"
	RuleUnknownType            = "unknown_extension_type"
	RuleVariablesNotAllowed    = "variables_not_allowed"
	RulePortsNotAllowed        = "ports_not_allowed"
	RuleDependenciesNotAllowed = "dependencies_not_allowed"
	RuleExposeNotAllowed       = "expose_not_allowed"
	RuleExtensionsNotAllowed   = "extensions_not_allowed"
	RuleMethodNotAllowed       = "method_not_allowed"
	RuleStepNotAllowed         = "step_not_allowed"
	RuleFetchNotAllowed        = "fetch_not_allowed"
	RuleRunNotAllowed          = "run_not_allowed"
	RuleElevatedNotAllowed     = "elevated_not_allowed"
	RuleUINotAllowed           = "ui_not_allowed"
	RuleOutsideFolder          = "outside_folder"
)

type Problem struct {
	Rule   string `json:"rule"             yaml:"rule"`
	Method string `json:"method,omitempty" yaml:"method,omitempty"`
	Step   *int   `json:"step,omitempty"   yaml:"step,omitempty"`
	Text   string `json:"text,omitempty"   yaml:"text,omitempty"`
}
