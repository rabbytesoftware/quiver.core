package removal

import (
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestRemovalError_Describe(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		err   *RemovalError
		want  map[string]any
		cause error
	}{
		{
			"a step that said why",
			&RemovalError{refused: skins, removed: []domain.Namespace{maps}, cause: &stepError{reason: "exit status 1"}},
			map[string]any{"namespaces": []string{skins.String()}, "removed": []string{maps.String()}, "message": "exit status 1"},
			apperrors.ErrStepFailed,
		},
		{
			"an extension that runs",
			&RemovalError{refused: maps, cause: apperrors.NewStateViolation("uninstall", "running")},
			map[string]any{"namespaces": []string{maps.String()}, "removed": []string{}, "message": "cannot uninstall: arrow is running"},
			apperrors.ErrStateViolation,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			code, sentence, detail := apperrors.Describe(tc.err)

			assert.Equal(t, apperrors.CodeExtensionRemovalFailed, code)
			assert.Equal(t, "an extension could not be removed", sentence)
			assert.Equal(t, tc.want, detail)
			assert.ErrorIs(t, tc.err, tc.cause)
			assert.ErrorContains(t, tc.err, tc.err.refused.String())
		})
	}
}
