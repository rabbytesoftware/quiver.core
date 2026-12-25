package storage

import (
	"strings"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type VersionRef struct {
	Namespace          domain.Namespace
	Metadata           domain.Arrow
	LastVersionCheckAt time.Time
}

func (v VersionRef) answersTo(
	ns domain.Namespace,
) bool {
	if v.Namespace.String() == ns.String() {
		return true
	}
	return v.Metadata.SelectorKind == domain.SelectorCommit &&
		strings.EqualFold(v.Namespace.Ref(), ns.Ref())
}
