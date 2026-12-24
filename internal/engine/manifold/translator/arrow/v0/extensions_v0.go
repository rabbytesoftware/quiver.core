package v0

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

type extensionsV0 struct {
	ByKey map[string]extensionTypeV0
	Order []string
}

func (e *extensionsV0) UnmarshalYAML(
	value *yaml.Node,
) error {
	err := value.Decode(&e.ByKey)
	if err != nil {
		return fmt.Errorf("extensions: %w", err)
	}
	e.Order = orderOf(value)
	return nil
}
