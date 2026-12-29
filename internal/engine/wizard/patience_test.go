package wizard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestPatienceOf_OnlyExecuteWaitsWithoutAnEnd(
	t *testing.T,
) {
	steps := &wizard{patience: time.Minute}

	assert.Zero(t, steps.patienceOf(domain.MethodExecute))
	for _, method := range []string{domain.MethodInstall, domain.MethodUpdate, domain.MethodUninstall, domain.MethodStop, "backup", ""} {
		assert.Equal(t, time.Minute, steps.patienceOf(method), method)
	}
}
