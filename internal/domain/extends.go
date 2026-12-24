package domain

import "strings"

type Extends struct {
	Arrow Namespace `yaml:"arrow" json:"arrow"`
	Type  string    `yaml:"type"  json:"type"`
}

func (e Extends) NamesOneArrow() bool {
	hasWildcard := strings.Contains(string(e.Arrow), "*")
	hasVersion := strings.Contains(string(e.Arrow), "@")
	return e.Arrow.Validate() == nil && !hasWildcard && !hasVersion
}
