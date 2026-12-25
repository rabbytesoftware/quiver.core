package download

type FailureDTO struct {
	Code    string         `json:"code" yaml:"code"`
	Message string         `json:"message" yaml:"message"`
	Detail  map[string]any `json:"detail,omitempty" yaml:"detail,omitempty"`
}
