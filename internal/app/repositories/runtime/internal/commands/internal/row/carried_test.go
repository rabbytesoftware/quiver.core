package row_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestCarried_IsACopyOfWhateverIsThere(
	t *testing.T,
) {
	current := domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}

	got := row.Carried(&current)
	got.State = domain.ArrowStateRunning

	assert.Equal(t, domain.ArrowStateReady, current.State)
	assert.Zero(t, row.Carried(nil))
}
