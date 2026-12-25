package bracket

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func addingATool(
	f *bracketFixture,
) {
	tool := domain.Namespace("github.com/user/tool@v1.*")
	f.graph.DiffDepsFn = func(_, _ *domain.Arrow) models.DepDiff {
		return models.DepDiff{Added: []domain.Namespace{tool}}
	}
	f.graph.DeclaredFn = func(*domain.Arrow) []domain.Namespace { return []domain.Namespace{tool} }
	f.runtime.GetStateFn = func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
		if ns == tool {
			return domain.ArrowStateAbsent, nil
		}
		return f.currentState(), nil
	}
}

func TestUpdater_ADependencyFails_WritesDownWhichOne(
	t *testing.T,
) {
	target := rollingTarget()
	f := newBracketFixture(domain.ArrowStateReady, &target)
	addingATool(f)
	f.runtime.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		ended := make(chan domainRuntime.ArrowRuntime, 1)
		ended <- domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{Method: domain.MethodInstall, JobID: "job-1", Outcome: domainRuntime.ExecutionOutcomeFailed}}
		return ended, func() {}, nil
	}
	uc := f.usecase()

	err := uc.Execute(t.Context(), rollingRow, domain.MethodUpdate, nil)

	require.ErrorIs(t, err, apperrors.ErrDependencyFailed)
	require.Len(t, uc.failures.Reasons(), 1)
	code, _, detail := apperrors.Describe(uc.failures.Reasons()[0])
	assert.Equal(t, "dependency_failed", code)
	assert.Equal(t, map[string]any{"namespaces": []string{"github.com/user/tool@v1.*"}}, detail)
}

func TestUpdater_TheReasonCannotBeWritten_StillRestores(
	t *testing.T,
) {
	target := rollingTarget()
	f := newBracketFixture(domain.ArrowStateReady, &target)
	f.runtime.BeginUpdateFn = func(context.Context, domainRuntime.RunOrder) error { return assert.AnError }
	uc := f.usecase()
	uc.failures.Err = apperrors.ErrDownloadNotFound

	err := uc.Execute(t.Context(), rollingRow, domain.MethodUpdate, nil)

	require.ErrorIs(t, err, assert.AnError)
	assert.Len(t, uc.failures.Reasons(), 1)
}

func TestUpdater_CoreStopsMeanwhile_WritesNoReason(
	t *testing.T,
) {
	target := rollingTarget()
	f := newBracketFixture(domain.ArrowStateReady, &target)
	ctx, stop := context.WithCancel(t.Context())
	f.runtime.BeginUpdateFn = func(context.Context, domainRuntime.RunOrder) error {
		stop()
		return ctx.Err()
	}
	uc := f.usecase()

	err := uc.Execute(ctx, rollingRow, domain.MethodUpdate, nil)

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, uc.failures.Reasons())
}
