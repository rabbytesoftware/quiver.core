package health

type DTO struct {
	Status    string `json:"status"`
	Reason    string `json:"reason,omitempty"`
	StartedBy string `json:"started_by,omitempty"`
}
