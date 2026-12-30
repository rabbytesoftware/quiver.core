package launch_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestBeginExecution_WhileAnAppOpenedByHandRuns(
	t *testing.T,
) {
	const ready, running = domain.ArrowStateReady, domain.ArrowStateRunning
	testCases := []struct {
		name        string
		method      string
		availableIn []domain.ArrowState
		want        error
		wantMethod  string
		wantBeside  bool
	}{
		{name: "the app itself", method: domain.MethodExecute, want: apperrors.ErrStateViolation, wantMethod: domain.MethodExecute},
		{name: "a method of an arrow at rest", method: "backup", availableIn: []domain.ArrowState{ready}, wantMethod: "backup"},
		{name: "a method of a running arrow", method: "reload", availableIn: []domain.ArrowState{running}, wantMethod: domain.MethodExecute, wantBeside: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows := newTestAsynxRuntime(t)
			seedReadyRuntime(t, rows, testNs())
			_, err := rows.SendWait(t.Context(), runtimecmds.BeginExecution{
				Namespace: testNs(), ExecutionID: "opened", Method: domain.MethodExecute, PID: 7, StartedAt: "then",
			})
			require.NoError(t, err)
			asm := &runtimeMocks.MockAssembler{AssembleFn: func(
				context.Context, domain.Namespace, string, map[string]string,
			) (assembler.ResolvedExecution, error) {
				return assembler.ResolvedExecution{AvailableIn: tc.availableIn}, nil
			}}
			repo := launch.New(rows, asm, func(ctx context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
				row, err := rows.Get(ctx, ns.String())
				return &row, err
			})

			err = repo.BeginExecution(t.Context(), testNs(), tc.method, nil)

			require.ErrorIs(t, err, tc.want)
			row, err := rows.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.wantMethod, row.Execution.Method)
			assert.Equal(t, tc.wantBeside, row.Execution.Beside != nil)
		})
	}
}
