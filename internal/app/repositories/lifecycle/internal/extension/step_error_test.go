package extension

import (
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestStepError_SaysWhatTheStepSaid(
	t *testing.T,
) {
	testCases := []struct {
		name string
		last *domainRuntime.Return
		want string
	}{
		{"no run is known", nil, "a step of the arrow failed"},
		{"no step said why", &domainRuntime.Return{Steps: []domainRuntime.StepProgress{{}}}, "a step of the arrow failed"},
		{
			"the second step said why",
			&domainRuntime.Return{Steps: []domainRuntime.StepProgress{{}, {Error: new("exit status 1")}}},
			"a step of the arrow failed: exit status 1",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := newStepError(tc.last)

			assert.ErrorIs(t, err, apperrors.ErrStepFailed)
			assert.EqualError(t, err, tc.want)
		})
	}
}
