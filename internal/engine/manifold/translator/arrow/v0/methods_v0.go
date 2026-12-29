package v0

import (
	"slices"

	"gopkg.in/yaml.v3"
)

const yamlMergeTag = "!!merge"

type methodsV0 struct {
	ByName map[string]methodV0
	Order  []string
}

func (m *methodsV0) UnmarshalYAML(
	value *yaml.Node,
) error {
	err := value.Decode(&m.ByName)
	if err != nil {
		return err
	}
	m.Order = orderOf(value)
	return nil
}

func orderOf(
	value *yaml.Node,
) []string {
	seen := make(map[string]bool)
	return slices.DeleteFunc(writtenNames(value), func(name string) bool {
		again := seen[name]
		seen[name] = true
		return again
	})
}

func writtenNames(
	node *yaml.Node,
) []string {
	switch node.Kind {
	case yaml.AliasNode:
		return writtenNames(node.Alias)
	case yaml.SequenceNode:
		return sequenceNames(node)
	case yaml.MappingNode:
		return mappingNames(node)
	case yaml.DocumentNode, yaml.ScalarNode:
		return nil
	default:
		return nil
	}
}

func sequenceNames(
	node *yaml.Node,
) (names []string) {
	for _, item := range node.Content {
		names = append(names, writtenNames(item)...)
	}
	return names
}

func mappingNames(
	node *yaml.Node,
) (names []string) {
	for i := 1; i < len(node.Content); i += 2 {
		names = append(names, entryNames(node.Content[i-1], node.Content[i])...)
	}
	return names
}

func entryNames(
	key *yaml.Node,
	value *yaml.Node,
) []string {
	if key.Tag == yamlMergeTag {
		return writtenNames(value)
	}
	return []string{key.Value}
}
