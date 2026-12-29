package runtime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestArrowRuntime_ValuesOf(
	t *testing.T,
) {
	row := domainRuntime.ArrowRuntime{
		Execution: &domainRuntime.Execution{
			Variables: map[string]string{"KEY": "stopping"},
			Stopping:  &domainRuntime.Execution{Variables: map[string]string{"KEY": "running"}},
		},
		LastReturn: &domainRuntime.Return{Variables: map[string]string{"KEY": "before"}},
	}

	assert.Equal(t, []string{"stopping", "running", "before"}, row.ValuesOf("KEY"))
	assert.Empty(t, (&domainRuntime.ArrowRuntime{}).ValuesOf("KEY"))
}
