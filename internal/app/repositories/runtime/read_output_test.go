package runtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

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

func TestReadOutput(
	t *testing.T,
) {
	broken := errors.New("disk gone")
	printed := domainRuntime.Output{Text: "ready\n", Next: 9}
	testCases := []struct {
		name string
		err  error
		want error
	}{
		{name: "printed"},
		{name: "this method never ran", err: wizard.ErrNoOutput, want: apperrors.ErrOutputNotFound},
		{name: "the file can't be read", err: broken, want: broken},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var asked wizard.OutputQuery
			w := &mocks.Wizard{ReadOutputFn: func(_ context.Context, query wizard.OutputQuery) (domainRuntime.Output, error) {
				asked = query
				return printed, tc.err
			}}
			repo, err := runtime.New(nil, nil, &appMocks.AsynxRuntime{}, w, nil, nil, nil, nil, nil, nil, nil, nil, domain.OSLinuxAMD64, nil, nil, nil)
			require.NoError(t, err)

			got, err := repo.ReadOutput(t.Context(), testNs(), domain.MethodExecute, 3, true)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.want == nil, got == printed)
			assert.Equal(t, wizard.OutputQuery{Namespace: testNs(), Method: domain.MethodExecute, Since: 3, Wait: true}, asked)
		})
	}
}

func TestBegun_TheWizardIsToldTheSecretsOfTheRun(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
		want []string
	}{
		{name: "what the manifest calls sensitive", want: []string{"hunter22"}},
		{name: "everything, when the manifest can't be read", err: errors.New("store down"), want: []string{"hunter22", "8080"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			told := make(chan []string, 1)
			w := &mocks.Wizard{StartFn: func(_ context.Context, req wizard.RunRequest) wizard.Execution {
				told <- req.Secrets
				return mocks.NewDoneExecution(domainRuntime.ExecutionOutcomeSuccess)
			}}
			getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) {
				return &domain.Arrow{Variables: []domain.Variable{{Name: "KEY", Sensitive: true}, {Name: "PORT"}}}, tc.err
			}
			ax := newTestAsynxRuntime(t)
			t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
			nothing := func(context.Context, domain.Namespace, time.Time) error { return nil }
			_, err := runtime.New(getArrow, getArrow, ax, w, nil, nil, nil, nothing, nil, nothing, nil, nil, domain.OSLinuxAMD64, nil, nil, nil)
			require.NoError(t, err)

			_, err = ax.Send(t.Context(), beginWith{variables: map[string]string{"KEY": "hunter22", "PORT": "8080"}})

			require.NoError(t, err)
			assert.ElementsMatch(t, tc.want, <-told)
		})
	}
}

type beginWith struct {
	variables map[string]string
}

func (beginWith) AggregateID() string { return testNs().String() }

func (beginWith) EventName() string { return "runtime.begun." + testNs().String() }

func (beginWith) ShouldSnapshot() bool { return true }

func (beginWith) Validate(*domainRuntime.ArrowRuntime) error { return nil }

func (c beginWith) EmitEvent(*domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateRunning, Execution: &domainRuntime.Execution{
		ID: "run", Method: domain.MethodExecute, Variables: c.variables,
	}}
}
