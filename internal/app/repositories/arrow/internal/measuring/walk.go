package measuring

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

type walk struct {
	waiting int
	cancel  context.CancelFunc
	ended   chan struct{}
	usage   diskusage.Usage
	err     error
}
