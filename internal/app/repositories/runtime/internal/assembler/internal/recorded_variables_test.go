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

func TestRecordedVariables(
	t *testing.T,
) {
	arrow := &domain.Arrow{Variables: []domain.Variable{{Name: "TOKEN"}}}
	steps := []domainStep.Step{domainStep.NewRunStep("stop", "./stop ${TOKEN}", false, "", true)}
	recorded := map[string]string{"TOKEN": "x", "WORKDIR": "/srv/game"}

	got, err := assemblerinternal.RecordedVariables(arrow, steps, recorded)
	require.NoError(t, err)
	_, missing := assemblerinternal.RecordedVariables(arrow, steps, nil)

	assert.Equal(t, recorded, got)
	assert.ErrorIs(t, missing, apperrors.ErrMissingVariable)
}
