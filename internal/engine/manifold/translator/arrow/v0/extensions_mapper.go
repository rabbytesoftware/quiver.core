package v0

import "github.com/rabbytesoftware/quiver.core/internal/domain"

func toExtensions(
	written extensionsV0,
) []domain.ExtensionType {
	var types []domain.ExtensionType
	for _, key := range written.order {
		accepted := written.byKey[key]
		types = append(types, domain.ExtensionType{
			Key:    key,
			Label:  accepted.Label,
			Plural: accepted.Plural,
			Rules:  toStepRules(accepted.Rules),
			Allow:  accepted.Allow,
		})
	}
	return types
}

func toStepRules(
	written map[string]stepRuleV0,
) map[string]domain.StepRule {
	rules := make(map[string]domain.StepRule, len(written))
	for method, rule := range written {
		rules[method] = domain.StepRule{Fetch: rule.Fetch, Run: rule.Run}
	}
	return rules
}
