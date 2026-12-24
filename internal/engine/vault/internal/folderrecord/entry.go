package folderrecord

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Entry struct {
	Folder    string           `json:"folder"`
	MovedFrom domain.Namespace `json:"moved_from,omitempty"`
	Removing  bool             `json:"removing,omitempty"`
}
