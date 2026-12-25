package folderrecord

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Removal struct {
	Folder    string           `json:"folder"`
	Row       domain.Namespace `json:"row"`
	MovedFrom domain.Namespace `json:"moved_from,omitempty"`
	Unproven  bool             `json:"unproven,omitempty"`
}
