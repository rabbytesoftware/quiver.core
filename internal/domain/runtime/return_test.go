package runtime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestReturn_Succeeded(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		ended *domainRuntime.Return
		want  bool
	}{
		{"nothing ended", nil, false},
		{"well", &domainRuntime.Return{Outcome: domainRuntime.ExecutionOutcomeSuccess}, true},
		{"badly", &domainRuntime.Return{Outcome: domainRuntime.ExecutionOutcomeFailed}, false},
		{"cancelled", &domainRuntime.Return{Outcome: domainRuntime.ExecutionOutcomeCancelled}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.ended.Succeeded())
		})
	}
}
