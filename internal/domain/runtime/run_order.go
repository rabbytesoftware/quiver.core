package runtime

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type RunOrder struct {
	Namespace domain.Namespace
	Method    string
	Variables map[string]string
	Manifest  *domain.Arrow
	TargetRef string
	JobID     string
	Holding   string
}
