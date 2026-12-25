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

func runStep() domainStep.Step {
	return domainStep.NewRunStep("test", "echo hi", false, "", true)
}

func targetWithInstall() domain.Target {
	return domain.Target{
		Lifecycle: domain.TargetLifecycle{
			Install: domainStep.StepList{runStep()},
		},
	}
}

func madeFor(
	target domain.Target,
) *domain.Arrow {
	return &domain.Arrow{Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: target}}
}

func TestStepsForMethod_Install(
	t *testing.T,
) {
	target := targetWithInstall()
	steps, availableIn, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, domain.MethodInstall)
	require.NoError(t, err)
	assert.NotEmpty(t, steps)
	assert.Nil(t, availableIn)
}

func TestStepsForMethod_Uninstall(
	t *testing.T,
) {
	target := domain.Target{
		Lifecycle: domain.TargetLifecycle{
			Uninstall: domainStep.StepList{runStep()},
		},
	}
	steps, availableIn, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, domain.MethodUninstall)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.Nil(t, availableIn)
}

func TestStepsForMethod_Update_WithSteps(
	t *testing.T,
) {
	target := domain.Target{
		Lifecycle: domain.TargetLifecycle{
			Update: domainStep.StepList{runStep()},
		},
	}
	steps, availableIn, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, domain.MethodUpdate)
	require.NoError(t, err)
	assert.NotEmpty(t, steps)
	assert.Nil(t, availableIn)
}

func TestStepsForMethod_Update_NoSteps_ReturnsEmpty(
	t *testing.T,
) {
	target := domain.Target{}
	steps, availableIn, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, domain.MethodUpdate)
	require.NoError(t, err)
	assert.Empty(t, steps)
	assert.Nil(t, availableIn)
}

func TestStepsForMethod_Update_NoUpdateSteps_ReinstallsInPlace(
	t *testing.T,
) {
	install := domainStep.StepList{runStep()}
	target := domain.Target{
		Lifecycle: domain.TargetLifecycle{Install: install},
	}
	steps, availableIn, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, domain.MethodUpdate)
	require.NoError(t, err)
	assert.Equal(t, []domainStep.Step(install), steps)
	assert.Nil(t, availableIn)
}

func TestStepsForMethod_Execute_WithSteps(
	t *testing.T,
) {
	target := domain.Target{
		Lifecycle: domain.TargetLifecycle{
			Execute: domainStep.StepList{runStep()},
		},
	}
	steps, availableIn, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, domain.MethodExecute)
	require.NoError(t, err)
	assert.NotEmpty(t, steps)
	assert.Nil(t, availableIn)
}

func TestStepsForMethod_Execute_NoSteps_MethodNotFound(
	t *testing.T,
) {
	target := domain.Target{}
	_, _, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, domain.MethodExecute)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestStepsForMethod_Stop_WithSteps(
	t *testing.T,
) {
	target := domain.Target{
		Lifecycle: domain.TargetLifecycle{
			Stop: domainStep.StepList{runStep()},
		},
	}
	steps, availableIn, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, domain.MethodStop)
	require.NoError(t, err)
	assert.NotEmpty(t, steps)
	assert.Nil(t, availableIn)
}

func TestStepsForMethod_Stop_NoSteps_MethodNotFound(
	t *testing.T,
) {
	target := domain.Target{}
	_, _, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, domain.MethodStop)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestStepsForMethod_CustomMethod_Found(
	t *testing.T,
) {
	target := domain.Target{
		Methods: map[string]domain.Method{
			"deploy": {
				Steps:       domainStep.StepList{runStep()},
				AvailableIn: []domain.ArrowState{domain.ArrowStateReady},
			},
		},
	}
	steps, availableIn, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, "deploy")
	require.NoError(t, err)
	assert.NotEmpty(t, steps)
	assert.Contains(t, availableIn, domain.ArrowStateReady)
}

func TestStepsForMethod_CustomMethod_NotFound(
	t *testing.T,
) {
	target := domain.Target{}
	_, _, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, "nonexistent")
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestStepsForMethod_CustomMethod_EmptySteps(
	t *testing.T,
) {
	target := domain.Target{
		Methods: map[string]domain.Method{
			"deploy": {Steps: domainStep.StepList{}},
		},
	}
	_, _, err := assemblerinternal.StepsForMethod(madeFor(target), domain.OSLinuxAMD64, "deploy")
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}
