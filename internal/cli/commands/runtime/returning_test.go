package runtime

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
)

const lostConnection = subject + ": the connection to Core was lost: how it went is unknown, and it may have gone on"

type fakeReturningCore struct {
	silentFor  int
	queues     []<-chan download.QueueEventDTO
	version    string
	versionErr error
	asked      int
}

func (f *fakeReturningCore) Health(
	context.Context,
) error {
	f.asked++
	if f.asked <= f.silentFor {
		return assert.AnError
	}
	return nil
}

func (f *fakeReturningCore) SubscribeDownloads(
	context.Context,
) (<-chan download.QueueEventDTO, error) {
	if len(f.queues) == 0 {
		return nil, assert.AnError
	}
	next := f.queues[0]
	f.queues = f.queues[1:]
	return next, nil
}

func (f *fakeReturningCore) GetArrow(
	context.Context,
	string,
) (apidto.ArrowDetailDTO, error) {
	return apidto.ArrowDetailDTO{ResolvedRef: f.version}, f.versionErr
}

type returnCase struct {
	core *fakeReturningCore
	want string
	took time.Duration
}

func TestReturning_UntilItEnds(
	t *testing.T,
) {
	done := func() <-chan download.QueueEventDTO { return queuesOf(ended("done", nil)) }
	failed := func() <-chan download.QueueEventDTO {
		return queuesOf(ended("failed", &download.FailureDTO{Code: "interrupted", Message: "it stopped"}))
	}
	atOnce := askingAgain
	tests := map[string]returnCase{
		"Core answers, and the job is done":         {&fakeReturningCore{silentFor: 3, queues: listed(done())}, "", 4 * askingAgain},
		"Core answers, and the job has failed":      {&fakeReturningCore{queues: listed(failed()), version: "v1"}, subject + ": it stopped; app is at v1", atOnce},
		"Core doesn't answer":                       {&fakeReturningCore{silentFor: 1000}, lostConnection, returnsWithin},
		"the list closes once more":                 {&fakeReturningCore{queues: listed(queuesOf(), done())}, "", 2 * askingAgain},
		"the list never stays":                      {&fakeReturningCore{}, lostConnection, mostReturns * askingAgain},
		"the job has failed, and nobody knows more": {&fakeReturningCore{queues: listed(failed()), versionErr: assert.AnError}, subject + ": it stopped\nwhich version app is at: " + assert.AnError.Error(), atOnce},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			synctest.Test(t, tc.check)
		})
	}
}

func listed(
	queues ...<-chan download.QueueEventDTO,
) []<-chan download.QueueEventDTO {
	return queues
}

func (r returnCase) check(
	t *testing.T,
) {
	began := time.Now()
	lost := returning{core: r.core, job: followedJob{id: "a", subject: subject}, ns: "app"}

	_, err := lost.untilItEnds(t.Context(), recording(&[]component.Step{}))

	assert.Equal(t, r.took, time.Since(began))
	if r.want == "" {
		require.NoError(t, err)
		return
	}
	require.EqualError(t, err, r.want)
}

func TestReturning_StopsWithItsContext(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	shown := []component.Step(nil)
	lost := returning{core: &fakeReturningCore{}, job: followedJob{id: "a", subject: subject}}

	_, err := lost.untilItEnds(ctx, recording(&shown))

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, []component.Step{{Name: returnStep, State: component.StepRunning}}, shown)
}

func TestReturning_StopsWithItsContextWhileItFollowsAgain(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		ctx, cancel := context.WithCancel(t.Context())
		core := &fakeReturningCore{queues: listed(make(chan download.QueueEventDTO))}
		lost := returning{core: core, job: followedJob{id: "a", subject: subject}}
		time.AfterFunc(time.Minute, cancel)

		_, err := lost.untilItEnds(ctx, recording(&[]component.Step{}))

		require.Equal(t, context.Canceled, err)
	})
}
