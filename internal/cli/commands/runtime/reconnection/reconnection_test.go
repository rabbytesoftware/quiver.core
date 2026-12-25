package reconnection

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
)

const lostConnection = "update app: the connection to Core was lost: how it went is unknown, and it may have gone on"

var errListClosed = errors.New("the list closed")

type fakeCore struct {
	silentFor int
	patience  int
	refuses   bool
	onRefusal func()
	ends      []error
	asked     int
	lengths   []time.Duration
	limited   bool
	shown     []component.Step
}

func (f *fakeCore) Health(
	context.Context,
) error {
	f.asked++
	if f.asked <= f.silentFor {
		return assert.AnError
	}
	return nil
}

func (f *fakeCore) SubscribeDownloads(
	context.Context,
) (<-chan download.QueueEventDTO, error) {
	if f.onRefusal != nil {
		f.onRefusal()
	}
	if f.refuses {
		return nil, assert.AnError
	}
	return make(chan download.QueueEventDTO), nil
}

func (f *fakeCore) follow(
	context.Context,
	<-chan download.QueueEventDTO,
) (download.JobDTO, error) {
	end := f.ends[0]
	f.ends = f.ends[1:]
	return download.JobDTO{ID: "a"}, end
}

func (f *fakeCore) pause(
	ctx context.Context,
	length time.Duration,
) bool {
	if ctx.Err() != nil || len(f.lengths) == f.patience {
		return false
	}
	_, f.limited = ctx.Deadline()
	f.lengths = append(f.lengths, length)
	return true
}

func (f *fakeCore) show(
	name string,
	state component.StepState,
) {
	f.shown = append(f.shown, component.Step{Name: name, State: state})
}

func hasLost(
	err error,
) bool {
	return errors.Is(err, errListClosed)
}

func (f *fakeCore) reconnection() Reconnection {
	f.patience = 20
	return New(f, "update app", f.follow, hasLost, f.pause, f.show)
}

type returnCase struct {
	core *fakeCore
	want string
	asks int
}

func TestReconnection_UntilItEnds(
	t *testing.T,
) {
	tests := map[string]returnCase{
		"Core answers, and the job is done":    {&fakeCore{silentFor: 3, ends: []error{nil}}, "", 4},
		"Core answers, and the job has failed": {&fakeCore{ends: []error{errors.New("it stopped")}}, "it stopped", 1},
		"Core doesn't answer":                  {&fakeCore{silentFor: 1000}, lostConnection, 20},
		"the list closes once more":            {&fakeCore{ends: []error{errListClosed, nil}}, "", 2},
		"the list can't be had":                {&fakeCore{refuses: true}, lostConnection, mostReturns},
	}
	for name, tc := range tests {
		t.Run(name, tc.check)
	}
}

func (r returnCase) check(
	t *testing.T,
) {
	_, err := r.core.reconnection().UntilItEnds(t.Context())

	assert.Equal(t, slices.Repeat([]time.Duration{askingAgain}, r.asks), r.core.lengths)
	assert.True(t, r.core.limited)
	if r.want == "" {
		require.NoError(t, err)
		return
	}
	require.EqualError(t, err, r.want)
}

func TestReconnection_StopsWithItsContext(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	core := &fakeCore{}

	_, err := core.reconnection().UntilItEnds(ctx)

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, []component.Step{{Name: returnStep, State: component.StepRunning}}, core.shown)
}

func TestReconnection_StopsWithItsContextWhileItFollows(
	t *testing.T,
) {
	core := &fakeCore{ends: []error{context.Canceled}}

	_, err := core.reconnection().UntilItEnds(t.Context())

	require.Equal(t, context.Canceled, err)
	assert.Equal(t, []component.Step{
		{Name: returnStep, State: component.StepRunning}, {Name: returnStep, State: component.StepDone},
	}, core.shown)
}

func TestReconnection_StopsWithItsContextAtTheLastRefusal(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	core := &fakeCore{refuses: true, onRefusal: atTheLastOf(mostReturns, cancel)}

	_, err := core.reconnection().UntilItEnds(ctx)

	require.Equal(t, context.Canceled, err)
}

func atTheLastOf(
	left int,
	do func(),
) func() {
	return func() {
		left--
		if left == 0 {
			do()
		}
	}
}
