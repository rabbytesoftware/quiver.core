package v0

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
)

func toExtensions(
	extensions extensionsV0,
) (types []domain.ExtensionType) {
	for _, key := range extensions.Order {
		types = append(types, toExtensionType(key, extensions.ByKey[key]))
	}
	return types
}

func toExtensionType(
	key string,
	written extensionTypeV0,
) domain.ExtensionType {
	return domain.ExtensionType{
		Key:    key,
		Label:  written.Label,
		Plural: written.Plural,
		Rules:  toStepRules(written),
		Allow:  toAllowances(written.Allow),
	}
}

func toStepRules(
	written extensionTypeV0,
) map[string]domain.StepRule {
	rules := make(map[string]domain.StepRule)
	for method, rule := range map[string]*stepRuleV0{
		domain.RuleInstall:       written.Install,
		domain.RuleUpdate:        written.Update,
		domain.RuleUninstall:     written.Uninstall,
		domain.RuleExecute:       written.Execute,
		domain.RuleStop:          written.Stop,
		domain.RuleCustomMethods: written.Methods,
	} {
		if rule == nil {
			continue
		}
		rules[method] = domain.StepRule{Fetch: rule.Fetch, Run: rule.Run}
	}
	return rules
}

func toAllowances(
	written []string,
) (allowances []allowance.Allowance) {
	for _, word := range written {
		allowances = append(allowances, allowance.Allowance(word))
	}
	return allowances
}
