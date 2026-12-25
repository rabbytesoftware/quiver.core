package output

import "github.com/rabbytesoftware/quiver.core/internal/app/models"

type DTO struct {
	Method      string `json:"method" yaml:"method"`
	ExecutionID string `json:"execution_id" yaml:"execution_id"`
	Text        string `json:"text" yaml:"text"`
	Truncated   bool   `json:"truncated" yaml:"truncated"`
	Running     bool   `json:"running" yaml:"running"`
}

func DTOFrom(
	read models.Output,
) DTO {
	return DTO{
		Method:      shown(read.Method),
		ExecutionID: read.ExecutionID,
		Text:        read.Text,
		Truncated:   read.Truncated,
		Running:     read.Running,
	}
}
