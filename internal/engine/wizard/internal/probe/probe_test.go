package probe

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

func asking(
	command string,
) models.RunRequest {
	return models.RunRequest{Steps: []domainstep.Step{
		domainstep.NewSignalStep("signal", domainstep.SignalKindKill, "", true),
		domainstep.NewRunStep("run", command, false, "", true),
	}}
}

func TestCheck_AProbeThatCouldOnlySayYes_IsRefused(
	t *testing.T,
) {
	require.ErrorIs(t, Check(models.RunRequest{}), models.ErrVacuousProbe)
	require.ErrorIs(t, Check(asking("")), models.ErrVacuousProbe)
	assert.NoError(t, Check(asking("tool --version")))
}

func TestRun_WithoutAWorkDir_HasAScratchDirectoryThatGoes(
	t *testing.T,
) {
	var dirs []string

	err := Run(context.Background(), asking("tool"), func(_ context.Context, req models.RunRequest, _ domainstep.Step) error {
		assert.DirExists(t, req.WorkDir)
		dirs = append(dirs, req.WorkDir)
		return nil
	})

	require.NoError(t, err)
	require.Len(t, dirs, 2)
	assert.Equal(t, dirs[0], dirs[1])
	assert.NoDirExists(t, dirs[0])
}

func TestRun_TheFirstFailure_IsTheAnswer(
	t *testing.T,
) {
	over, cancel := context.WithCancel(context.Background())
	cancel()
	testCases := map[string]struct {
		ctx   context.Context
		want  error
		calls int
	}{
		"a step fails":    {ctx: context.Background(), want: os.ErrNotExist, calls: 1},
		"it is cancelled": {ctx: over, want: context.Canceled},
	}
	for name, tc := range testCases {
		t.Run(name, func(
			t *testing.T,
		) {
			calls := 0
			req := asking("tool")
			req.WorkDir = t.TempDir()

			err := Run(tc.ctx, req, func(context.Context, models.RunRequest, domainstep.Step) error {
				calls++
				return os.ErrNotExist
			})

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.calls, calls)
			assert.DirExists(t, req.WorkDir)
		})
	}
}
