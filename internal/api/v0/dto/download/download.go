package download

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type DTO struct {
	State    string `json:"state" yaml:"state" enums:"waiting,loading,paused"`
	Place    int    `json:"place" yaml:"place"`
	Received int64  `json:"received" yaml:"received"`
	Total    *int64 `json:"total,omitempty" yaml:"total,omitempty"`
}

type ChangeDTO struct {
	Paused *bool `json:"paused,omitempty" yaml:"paused,omitempty"`
	Place  *int  `json:"place,omitempty" yaml:"place,omitempty" minimum:"0"`
}

func (c ChangeDTO) IsUsable() bool {
	if c.Place != nil && *c.Place < 0 {
		return false
	}
	return c.Paused != nil || c.Place != nil
}

func From(
	d *domainRuntime.Download,
) *DTO {
	if d == nil {
		return nil
	}
	return &DTO{State: d.State, Place: d.Place, Received: d.Received, Total: d.Total}
}
