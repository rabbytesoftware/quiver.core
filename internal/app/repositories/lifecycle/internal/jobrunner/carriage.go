package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type carriage struct {
	ns     domain.Namespace
	cancel context.CancelCauseFunc
	ended  chan struct{}
}
