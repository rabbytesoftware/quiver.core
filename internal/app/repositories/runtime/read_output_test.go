package runtime_test

import (
	"context"
	"errors"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func readingFrom(
	t *testing.T,
	rowErr error,
	arrowErr error,
	w *mocks.Wizard,
) runtime.Runtime {
	t.Helper()
	ax := &appMocks.AsynxRuntime{GetFn: func(context.Context, string) (domainRuntime.ArrowRuntime, error) {
		return domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{
			Variables: map[string]string{"KEY": "hunter22", "PORT": "8080"},
		}}, rowErr
	}}
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Variables: []domain.Variable{
			{Name: "KEY", Default: "changeme", Sensitive: true}, {Name: "PORT"},
		}}, arrowErr
	}
	repo, err := runtime.New(getArrow, getArrow, ax, w, nil, nil, nil, nil, nil, nil, nil, nil, domain.OSLinuxAMD64, nil, nil)
	require.NoError(t, err)
	return repo
}

func TestReadOutput_AsksTheWizardWithTheSecretsOfTheRow(
	t *testing.T,
) {
	printed := domainRuntime.Output{Text: "ready\n", Next: 9}
	var asked wizard.OutputQuery
	repo := readingFrom(t, nil, nil, &mocks.Wizard{ReadOutputFn: func(_ context.Context, query wizard.OutputQuery) (domainRuntime.Output, error) {
		asked = query
		return printed, nil
	}})

	got, err := repo.ReadOutput(t.Context(), testNs(), domain.MethodExecute, 3, true)

	require.NoError(t, err)
	assert.Equal(t, printed, got)
	assert.Equal(t, wizard.OutputQuery{
		Namespace: testNs(), Method: domain.MethodExecute, Since: 3, Wait: true, Secrets: []string{"changeme", "hunter22"},
	}, asked)
}

func TestReadOutput_Refused(
	t *testing.T,
) {
	broken := errors.New("store down")
	testCases := []struct {
		name      string
		rowErr    error
		arrowErr  error
		wizardErr error
		want      error
	}{
		{name: "it never ran", rowErr: asynxModels.ErrNotFound, want: apperrors.ErrOutputNotFound},
		{name: "the row can't be read", rowErr: broken, want: broken},
		{name: "who knows the secrets is gone", arrowErr: asynxModels.ErrNotFound, want: apperrors.ErrNotFound},
		{name: "this method never ran", wizardErr: wizard.ErrNoOutput, want: apperrors.ErrOutputNotFound},
		{name: "the file can't be read", wizardErr: broken, want: broken},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repo := readingFrom(t, tc.rowErr, tc.arrowErr, &mocks.Wizard{ReadOutputFn: func(context.Context, wizard.OutputQuery) (domainRuntime.Output, error) {
				return domainRuntime.Output{}, tc.wizardErr
			}})

			_, err := repo.ReadOutput(t.Context(), testNs(), domain.MethodExecute, 0, false)

			require.ErrorIs(t, err, tc.want)
		})
	}
}
