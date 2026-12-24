package v0

import "gopkg.in/yaml.v3"

type textsV0 []string

func (t *textsV0) UnmarshalYAML(
	value *yaml.Node,
) error {
	if value.Kind != yaml.ScalarNode {
		return value.Decode((*[]string)(t))
	}
	*t = textsV0{value.Value}
	return nil
}
