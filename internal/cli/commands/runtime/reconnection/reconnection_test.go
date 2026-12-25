package reconnection

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
)

const lostConnection = "update app: the connection to Core was lost: how it went is unknown, and it may have gone on"

var errListClosed = errors.New("the list closed")

type fakeCore struct {
	silentFor  int
	refuses    bool
	onRefusal  func()
	ends       []error
	version    string
	versionErr error
	asked      int
	shown      []component.Step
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

func (f *fakeCore) GetArrow(
	context.Context,
	string,
) (apidto.ArrowDetailDTO, error) {
	return apidto.ArrowDetailDTO{ResolvedRef: f.version}, f.versionErr
}

func (f *fakeCore) follow(
	context.Context,
	<-chan download.QueueEventDTO,
) (download.JobDTO, error) {
	end := f.ends[0]
	f.ends = f.ends[1:]
	return download.JobDTO{ID: "a"}, end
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
	return New(f, "update app", "app", f.follow, hasLost, f.show)
}

type returnCase struct {
	core *fakeCore
	want string
	took time.Duration
}

func TestReconnection_UntilItEnds(
	t *testing.T,
) {
	stopped := errors.New("it stopped")
	tests := map[string]returnCase{
		"Core answers, and the job is done":         {&fakeCore{silentFor: 3, ends: []error{nil}}, "", 4 * askingAgain},
		"Core answers, and the job has failed":      {&fakeCore{ends: []error{stopped}, version: "v1"}, "it stopped; app is at v1", askingAgain},
		"Core doesn't answer":                       {&fakeCore{silentFor: 1000}, lostConnection, returnsWithin},
		"the list closes once more":                 {&fakeCore{ends: []error{errListClosed, nil}}, "", 2 * askingAgain},
		"the list can't be had":                     {&fakeCore{refuses: true}, lostConnection, mostReturns * askingAgain},
		"the job has failed, and nobody knows more": {&fakeCore{ends: []error{stopped}, versionErr: assert.AnError}, "it stopped\nwhich version app is at: " + assert.AnError.Error(), askingAgain},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			synctest.Test(t, tc.check)
		})
	}
}

func (r returnCase) check(
	t *testing.T,
) {
	began := time.Now()

	_, err := r.core.reconnection().UntilItEnds(t.Context())

	assert.Equal(t, r.took, time.Since(began))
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
	synctest.Test(t, func(
		t *testing.T,
	) {
		ctx, cancel := context.WithCancel(t.Context())
		core := &fakeCore{}
		follow := func(
			ctx context.Context,
			_ <-chan download.QueueEventDTO,
		) (download.JobDTO, error) {
			cancel()
			return download.JobDTO{}, ctx.Err()
		}

		_, err := New(core, "update app", "app", follow, hasLost, core.show).UntilItEnds(ctx)

		require.Equal(t, context.Canceled, err)
		assert.Equal(t, []component.Step{
			{Name: returnStep, State: component.StepRunning}, {Name: returnStep, State: component.StepDone},
		}, core.shown)
	})
}

func TestReconnection_StopsWithItsContextAtTheLastRefusal(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		core := &fakeCore{refuses: true, onRefusal: atTheLastOf(mostReturns, cancel)}

		_, err := core.reconnection().UntilItEnds(ctx)

		require.Equal(t, context.Canceled, err)
	})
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

func TestReconnection_Version(
	t *testing.T,
) {
	version, err := (&fakeCore{version: "v2"}).reconnection().Version(t.Context(), "app@nightly")
	require.NoError(t, err)
	assert.Equal(t, "v2", version)

	_, err = (&fakeCore{versionErr: assert.AnError}).reconnection().Version(t.Context(), "app@nightly")
	require.ErrorIs(t, err, assert.AnError)
}
