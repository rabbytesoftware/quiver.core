package runner

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

type recordingHandler struct {
	ran []domainstep.RunStep
}

func (h *recordingHandler) Execute(
	_ context.Context,
	_ wizstep.Request,
	s domainstep.RunStep,
) error {
	h.ran = append(h.ran, s)
	return nil
}

func TestAdapted_Execute(
	t *testing.T,
) {
	run := domainstep.NewRunStep("r", "true", false, "", true)
	testCases := []struct {
		name    string
		step    domainstep.Step
		wantRan []domainstep.RunStep
		wantErr string
	}{
		{name: "a step of the handler's type runs", step: run, wantRan: []domainstep.RunStep{run}},
		{
			name:    "a step of another type is refused",
			step:    domainstep.NewExposeStep("cli", "tool", "tool"),
			wantErr: "adapt: step type mismatch: expected step.RunStep, got step.ExposeStep",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			handler := &recordingHandler{}

			err := adapted[domainstep.RunStep]{handler: handler}.execute(context.Background(), wizstep.Request{}, tc.step)

			assert.Equal(t, tc.wantRan, handler.ran)
			assertRefusal(t, tc.wantErr, err)
		})
	}
}

func assertRefusal(
	t *testing.T,
	want string,
	err error,
) {
	t.Helper()
	if want == "" {
		assert.NoError(t, err)
		return
	}
	assert.EqualError(t, err, want)
}
