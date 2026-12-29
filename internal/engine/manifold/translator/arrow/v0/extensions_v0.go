package v0

import (
	"cmp"
	"maps"
	"slices"

	"gopkg.in/yaml.v3"
)

type extensionsV0 struct {
	byKey map[string]extensionTypeV0
	order []string
}

func (e *extensionsV0) UnmarshalYAML(
	value *yaml.Node,
) error {
	if err := value.Decode(&e.byKey); err != nil {
		return err
	}
	place := make(map[string]int, len(value.Content))
	for i, node := range value.Content {
		place[node.Value] = i
	}
	e.order = slices.Sorted(maps.Keys(e.byKey))
	slices.SortStableFunc(e.order, func(
		a string,
		b string,
	) int {
		return cmp.Compare(place[a], place[b])
	})
	return nil
}
