package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestMockSwitchedRuntime_AnswersWhatItIsGiven(
	t *testing.T,
) {
	quiet := &mocks.MockSwitchedRuntime{}
	failing := &mocks.MockSwitchedRuntime{
		OnRuntimeInheritedFn: func(
			func(
				ctx context.Context,
				rt domainRuntime.ArrowRuntime,
			),
		) error {
			return assert.AnError
		},
		InheritFn: func(
			context.Context,
			domain.Namespace,
			domain.Namespace,
		) error {
			return assert.AnError
		},
	}

	assert.NoError(t, quiet.OnRuntimeInherited(nil))
	assert.NoError(t, quiet.EndRuns(t.Context(), "a"))
	assert.NoError(t, quiet.Inherit(t.Context(), "github.com/u/r@stable", "github.com/u/r@nightly"))
	assert.ErrorIs(t, failing.OnRuntimeInherited(nil), assert.AnError)
	assert.ErrorIs(t, failing.Inherit(t.Context(), "github.com/u/r@stable", "github.com/u/r@nightly"), assert.AnError)
}
