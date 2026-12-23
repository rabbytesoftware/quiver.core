package method

type MethodDTO struct {
	Name        string     `json:"name" yaml:"name"`
	Kind        string     `json:"kind" yaml:"kind" enums:"lifecycle,custom"`
	AvailableIn []string   `json:"available_in,omitempty" yaml:"available_in,omitempty"`
	Consent     ConsentDTO `json:"consent" yaml:"consent"`
}
