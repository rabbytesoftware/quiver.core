package libs

// MutationResponse is the envelope returned by write operations.
type MutationResponse struct {
	Success   bool   `json:"success"`
	Namespace string `json:"namespace,omitempty"`
}

// MutationResultResponse is the envelope returned by write operations that
// report what they did.
type MutationResultResponse struct {
	Success   bool   `json:"success"`
	Namespace string `json:"namespace,omitempty"`
	Data      any    `json:"data,omitempty"`
}

// QueryResponse is the envelope returned by read operations.
type QueryResponse struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
}

// ErrResponse is the envelope returned on errors.
type ErrResponse struct {
	Success   bool           `json:"success"`
	Error     string         `json:"error"`
	Code      string         `json:"code,omitempty"`
	Detail    map[string]any `json:"detail,omitempty"`
	Namespace string         `json:"namespace,omitempty"`
}
