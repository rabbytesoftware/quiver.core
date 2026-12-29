package download

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type DTO struct {
	State    string `json:"state" yaml:"state" enums:"waiting,loading"`
	Place    int    `json:"place" yaml:"place"`
	Received int64  `json:"received" yaml:"received"`
	Total    *int64 `json:"total,omitempty" yaml:"total,omitempty"`
}

func From(
	d *domainRuntime.Download,
) *DTO {
	if d == nil {
		return nil
	}
	return &DTO{State: d.State, Place: d.Place, Received: d.Received, Total: d.Total}
}
