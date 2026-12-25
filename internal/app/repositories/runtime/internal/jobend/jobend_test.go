package jobend_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/jobend"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const game = domain.Namespace("github.com/acme/game@stable")

type world struct {
	ended   []string
	endErr  error
	listErr error
	readErr error
	leave   func()
	rows    []*domainRuntime.ArrowRuntime
}

func (w *world) end(
	_ context.Context,
	jobID string,
) error {
	w.ended = append(w.ended, jobID)
	return w.endErr
}

func (w *world) names(
	context.Context,
) ([]domain.Namespace, error) {
	return []domain.Namespace{game}, w.listErr
}

func (w *world) current(
	context.Context,
	domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	if len(w.rows) == 0 {
		w.leave()
		return nil, assert.AnError
	}
	row := w.rows[0]
	w.rows = w.rows[1:]
	return row, w.readErr
}

func until(
	ctx context.Context,
	_ domain.Namespace,
	isOver func(
		ctx context.Context,
	) (bool, error),
) error {
	over, err := isOver(ctx)
	for err == nil && !over {
		over, err = isOver(ctx)
	}
	return err
}

func TestEndRuns_ARunThatIsNotWatchedYet_IsWaitedFor(
	t *testing.T,
) {
	running := &domainRuntime.ArrowRuntime{Ref: game, State: domain.ArrowStateUpdating, Execution: &domainRuntime.Execution{ID: "run", JobID: "a"}}
	over := &domainRuntime.ArrowRuntime{Ref: game, State: domain.ArrowStateReady}
	tests := map[string]struct {
		world world
		jobID string
		want  error
	}{
		"it goes on":                               {world{rows: []*domainRuntime.ArrowRuntime{running, running}}, "a", context.Canceled},
		"it is over, whatever told it":             {world{rows: []*domainRuntime.ArrowRuntime{running, over}}, "a", nil},
		"nothing was installed":                    {world{rows: []*domainRuntime.ArrowRuntime{nil}}, "a", nil},
		"it is one of another job":                 {world{rows: []*domainRuntime.ArrowRuntime{running}}, "b", nil},
		"a row that can't be read holds nobody up": {world{rows: []*domainRuntime.ArrowRuntime{running}, readErr: assert.AnError}, "a", nil},
		"what runs can't be listed":                {world{listErr: assert.AnError}, "a", assert.AnError},
		"what is watched goes on":                  {world{endErr: assert.AnError}, "a", assert.AnError},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ctx, leave := context.WithCancel(t.Context())
			defer leave()
			w := tc.world
			w.leave = leave

			err := jobend.New(w.end, w.names, w.current, until).EndRuns(ctx, tc.jobID)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, []string{tc.jobID}, w.ended)
			assert.Empty(t, w.rows)
		})
	}
}
