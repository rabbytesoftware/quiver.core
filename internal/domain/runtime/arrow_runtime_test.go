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
			Variables: map[string]string{"KEY": "stopping", "PORT": "8080"},
			Stopping:  &domainRuntime.Execution{Variables: map[string]string{"KEY": "running"}},
			Beside:    &domainRuntime.Execution{Variables: map[string]string{"KEY": "beside"}},
		},
		LastReturn: &domainRuntime.Return{Variables: map[string]string{"KEY": "before"}},
	}

	isKey := func(variable string) bool { return variable == "KEY" }

	assert.Equal(t, []string{"stopping", "beside", "running", "before"}, row.ValuesOf(isKey))
	assert.Empty(t, (&domainRuntime.ArrowRuntime{}).ValuesOf(isKey))
}
