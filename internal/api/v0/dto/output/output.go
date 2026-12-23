package output

type OutputDTO struct {
	Method      string `json:"method" yaml:"method"`
	ExecutionID string `json:"execution_id" yaml:"execution_id"`
	Text        string `json:"text" yaml:"text"`
	Truncated   bool   `json:"truncated" yaml:"truncated"`
	Running     bool   `json:"running" yaml:"running"`
}
