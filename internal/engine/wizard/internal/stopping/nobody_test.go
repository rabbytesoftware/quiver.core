package stopping

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

func TestNobody_Signal_IsAlwaysDone(
	t *testing.T,
) {
	for _, kind := range []domainstep.SignalKind{domainstep.SignalKindGraceful, domainstep.SignalKindKill} {
		assert.NoError(t, nobody{}.Signal(t.Context(), kind, models.SignalPatience))
	}
}
