package runtime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestProcessID_IsIdentified_NeedsTheNumberAndTheBirth(
	t *testing.T,
) {
	tests := map[string]struct {
		id   domainRuntime.ProcessID
		want bool
	}{
		"both":          {domainRuntime.ProcessID{PID: 4821, Birth: "1"}, true},
		"only a number": {domainRuntime.ProcessID{PID: 4821}, false},
		"only a birth":  {domainRuntime.ProcessID{Birth: "1"}, false},
		"nothing":       {domainRuntime.ProcessID{}, false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, tc.id.IsIdentified())
		})
	}
}
