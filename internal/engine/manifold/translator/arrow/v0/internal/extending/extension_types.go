package extending

import (
	"cmp"
	"maps"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type extensionTypes []domain.ExtensionType

func (e *extensionTypes) UnmarshalYAML(
	value *yaml.Node,
) error {
	var written map[string]struct {
		Label  string                      `yaml:"label"`
		Plural string                      `yaml:"plural"`
		Allow  []string                    `yaml:"allow"`
		Rules  map[string]map[string]texts `yaml:",inline"`
	}
	if err := value.Decode(&written); err != nil {
		return err
	}
	place := make(map[string]int, len(value.Content))
	for i, node := range value.Content {
		place[node.Value] = i
	}
	for _, key := range slices.Sorted(maps.Keys(written)) {
		accepted := domain.ExtensionType{Key: key, Label: written[key].Label, Plural: written[key].Plural, Allow: written[key].Allow}
		accepted.Rules = make(map[string]domain.StepRule, len(written[key].Rules))
		for method, rule := range written[key].Rules {
			accepted.Rules[method] = domain.StepRule{Fetch: rule["fetch"], Run: rule["run"]}
		}
		*e = append(*e, accepted)
	}
	slices.SortStableFunc(*e, func(a, b domain.ExtensionType) int {
		return cmp.Compare(place[a.Key], place[b.Key])
	})
	return nil
}
