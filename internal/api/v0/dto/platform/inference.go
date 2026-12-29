package platform

type InferenceDTO struct {
	Confidence string   `json:"confidence" yaml:"confidence"`
	Warnings   []string `json:"warnings" yaml:"warnings"`
}
