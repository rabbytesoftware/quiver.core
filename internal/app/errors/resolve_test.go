package errors_test

import (
	"errors"
	"fmt"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
)

func TestFromResolve_Classifies(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
		want error
	}{
		{name: "a ref that holds no manifest", err: fmt.Errorf("at v1.3.0: %w", manifoldresolver.ErrManifestNotFound), want: apperrors.ErrNotFound},
		{name: "a definitive not found", err: manifoldresolver.ErrNotFound, want: apperrors.ErrNotFound},
		{name: "an invalid manifest", err: ruleset.ErrInvalidManifest, want: apperrors.ErrInvalidManifest},
		{name: "an unsupported platform", err: ruleset.ErrNoSupportedPlatform, want: apperrors.ErrPlatformNotSupported},
		{name: "an already classified error", err: fmt.Errorf("x: %w", apperrors.ErrStateViolation), want: apperrors.ErrStateViolation},
		{name: "an unreachable remote", err: errors.New("dial tcp: refused"), want: apperrors.ErrFetchFailed},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.ErrorIs(t, apperrors.FromResolve(tc.err), tc.want)
		})
	}
	assert.NoError(t, apperrors.FromResolve(nil))
}

func TestFromRead(
	t *testing.T,
) {
	other := errors.New("boom")

	assert.ErrorIs(t, apperrors.FromRead(fmt.Errorf("get: %w", asynxModels.ErrNotFound)), apperrors.ErrNotFound)
	assert.Equal(t, other, apperrors.FromRead(other))
	assert.NoError(t, apperrors.FromRead(nil))
}
