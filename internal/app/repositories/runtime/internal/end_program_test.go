package runtimeinternal_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestRecoverTransients_AnInstallWithAProgram_EndsItBeforeTheRowIsRecovered(
	t *testing.T,
) {
	for name, endErr := range map[string]error{"it ends": nil, "it can't be ended": assert.AnError} {
		t.Run(name, func(
			t *testing.T,
		) {
			ns := testNs()
			ctx := context.Background()
			rows := newTestAsynxRuntime(t)
			_, err := rows.Send(ctx, runtimecmds.BeginInstall{Namespace: ns, ExecutionID: "install"})
			require.NoError(t, err)
			_, err = rows.Send(ctx, runtimecmds.RecordPID{Namespace: ns, ExecutionID: "install", PID: 42, StartedAt: "1/1"})
			require.NoError(t, err)
			calls := 0
			w := &mocks.Wizard{EndProgramFn: func(_ context.Context, ended domain.Namespace, runID string, pid int, startedAt string) error {
				calls++
				row, err := rows.Get(ctx, ns.String())
				assert.NoError(t, err)
				assert.Equal(t, domain.ArrowStateInstalling, row.State)
				assert.Equal(t, []any{ns, "install", 42, "1/1"}, []any{ended, runID, pid, startedAt})
				return endErr
			}}
			catalog := &mockCatalog{listResult: []models.ArrowView{makeArrowView(ns)}}

			recoverAll(catalog.listFn(), func(context.Context) ([]domain.Namespace, error) { return nil, nil }, rows, w, runtimeinternal.CatalogHooks{})

			row, err := rows.Get(ctx, ns.String())
			require.NoError(t, err)
			assert.Equal(t, domain.ArrowStateAbsent, row.State)
			assert.Equal(t, 1, calls)
		})
	}
}
