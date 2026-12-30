package domain

type Extending struct {
	Extends    *Extends        `yaml:"extends,omitempty"    json:"extends,omitempty"`
	Extensions []ExtensionType `yaml:"extensions,omitempty" json:"extensions,omitempty"`
}
