package downloadjob

type Ending struct {
	Outcome Stage          `json:"outcome" yaml:"outcome"`
	Code    string         `json:"code,omitempty" yaml:"code,omitempty"`
	Message string         `json:"message,omitempty" yaml:"message,omitempty"`
	Detail  map[string]any `json:"detail,omitempty" yaml:"detail,omitempty"`
}
