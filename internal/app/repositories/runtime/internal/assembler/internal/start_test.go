package assemblerinternal_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestStepsForMethod_Execute_IsRefusedByWhatStartableAnswers(
	t *testing.T,
) {
	open := domainStep.NewRunStep("Start", `exec "${ARROW_APP}"`, false, "", true)
	app := domain.Target{Lifecycle: domain.TargetLifecycle{Execute: domainStep.StepList{open}}}
	testCases := []struct {
		name      string
		targets   map[domain.OS]domain.Target
		appPlaced *bool
		want      []domainStep.Step
		refusal   error
	}{
		{name: "an app that was placed", targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: app}, appPlaced: new(true), want: []domainStep.Step{open}},
		{name: "an app nobody knows about", targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: app}, want: []domainStep.Step{open}},
		{name: "an app that wasn't placed", targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: app}, appPlaced: new(false), refusal: apperrors.ErrNoApp},
		{name: "nothing to start", targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {}}, refusal: apperrors.ErrMethodNotFound},
		{name: "made for another machine", targets: map[domain.OS]domain.Target{domain.OSWindowsAMD64: app}, refusal: apperrors.ErrPlatformNotSupported},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow := &domain.Arrow{Targets: tc.targets, AppPlaced: tc.appPlaced}

			steps, availableIn, err := assemblerinternal.StepsForMethod(arrow, domain.OSLinuxAMD64, domain.MethodExecute)

			require.ErrorIs(t, err, tc.refusal)
			assert.Equal(t, tc.want, steps)
			assert.Nil(t, availableIn)
			assert.Equal(t, tc.refusal == nil, arrow.Startable(domain.OSLinuxAMD64))
		})
	}
}
