package extending

import "gopkg.in/yaml.v3"

type texts []string

func (t *texts) UnmarshalYAML(
	value *yaml.Node,
) error {
	if value.Kind != yaml.ScalarNode {
		return value.Decode((*[]string)(t))
	}
	*t = texts{value.Value}
	return nil
}
