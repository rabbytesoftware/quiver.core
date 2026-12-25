package conclusion_test

import (
	"cmp"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/conclusion"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	stable  = domain.Namespace("github.com/acme/app@stable")
	nightly = domain.Namespace("github.com/acme/app@nightly")
)

type core struct {
	runtimes map[domain.Namespace]*domainRuntime.ArrowRuntime
	readErr  error
	queue    downloadjob.Queue
	queueErr error
	stepsErr error
	workErr  error
	calls    []string
	waited   []domain.Namespace
	ending   *downloadjob.Ending

	hasArrived bool
	arriveErr  error
}

func (c *core) GetRuntime(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return c.runtimes[ns], c.readErr
}

func (c *core) Queue(
	context.Context,
) (downloadjob.Queue, error) {
	return c.queue, c.queueErr
}

func (c *core) RecordSteps(
	_ context.Context,
	id string,
) error {
	if c.stepsErr != nil {
		return c.stepsErr
	}
	c.calls = append(c.calls, "steps")
	c.queue.Jobs = []downloadjob.Job{{ID: id, Stepped: true}}
	return nil
}

func (c *core) Finish(
	_ context.Context,
	_ string,
	ending downloadjob.Ending,
) error {
	c.ending = &ending
	return nil
}

func (c *core) Record(
	_ context.Context,
	job downloadjob.Job,
) error {
	c.waited = append(c.waited, job.WaitingFor)
	c.calls = append(c.calls, "record")
	return c.workErr
}

func (c *core) Restore(
	context.Context,
	downloadjob.Job,
) error {
	c.calls = append(c.calls, "restore")
	return c.workErr
}

func (c *core) HasArrived(
	context.Context,
	downloadjob.Job,
) (bool, error) {
	return c.hasArrived, c.arriveErr
}

type hopelessError struct{}

func (hopelessError) Error() string {
	return "hopeless"
}

func (hopelessError) IsLasting() bool {
	return true
}

func endedWell() *domainRuntime.ArrowRuntime {
	return &domainRuntime.ArrowRuntime{LastJobReturn: &domainRuntime.Return{JobID: "a", Outcome: domainRuntime.ExecutionOutcomeSuccess}}
}

func TestConclude(
	t *testing.T,
) {
	update := downloadjob.Job{ID: "a", Namespace: stable, Verb: downloadjob.VerbUpdate}
	switching := downloadjob.Job{ID: "a", Namespace: stable, SwitchTo: nightly, Verb: downloadjob.VerbSwitch}
	install := downloadjob.Job{ID: "a", Namespace: stable, Verb: downloadjob.VerbInstall}
	done := &downloadjob.Ending{Outcome: downloadjob.StageDone}
	interrupted := &downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: "interrupted", Message: "quiver stopped while the steps ran",
	}
	known := &downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: "dependency_failed"}
	refused := &downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: "state_violation", Message: "state violation"}
	on := func(
		ns domain.Namespace,
	) map[domain.Namespace]*domainRuntime.ArrowRuntime {
		return map[domain.Namespace]*domainRuntime.ArrowRuntime{ns: endedWell()}
	}
	tests := []struct {
		name    string
		job     downloadjob.Job
		reason  error
		core    core
		calls   []string
		ending  *downloadjob.Ending
		isAgain bool
	}{
		{name: "an install that ended well", job: install, core: core{runtimes: on(stable)}, ending: done},
		{name: "an install that was cut off", job: install, ending: interrupted},
		{name: "an update that ended well", job: update, core: core{runtimes: on(stable)}, calls: []string{"record"}, ending: done},
		{name: "an update that was cut off", job: update, calls: []string{"restore"}, ending: interrupted},
		{
			name: "an update that can't be recorded", job: update,
			core: core{runtimes: on(stable), workErr: apperrors.ErrStateViolation}, calls: []string{"record"}, ending: refused,
		},
		{
			name: "an update that can't be put back", job: update,
			core: core{workErr: apperrors.ErrNotFound}, calls: []string{"restore"}, ending: interrupted,
		},
		{
			name: "an update that can't be recorded yet", job: update,
			core: core{runtimes: on(stable), workErr: assert.AnError}, calls: []string{"record"}, isAgain: true,
		},
		{name: "an update that can't be put back yet", job: update, core: core{workErr: assert.AnError}, calls: []string{"restore"}, isAgain: true},
		{
			name: "an update that was cut off and is there all the same", job: update,
			core: core{hasArrived: true}, calls: []string{"record"}, ending: done,
		},
		{name: "nobody can tell yet whether it is there", job: update, core: core{arriveErr: assert.AnError}, isAgain: true},
		{
			name: "an update that failed, of a version that is there", job: update, reason: apperrors.ErrStepFailed,
			core: core{hasArrived: true}, calls: []string{"restore"},
			ending: &downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: "step_failed", Message: apperrors.ErrStepFailed.Error()},
		},
		{name: "a switch under its new name", job: switching, core: core{runtimes: on(nightly)}, calls: []string{"steps", "record"}, ending: done},
		{
			name: "a switch is never given up after its steps", job: switching,
			core: core{runtimes: on(stable), workErr: apperrors.ErrStateViolation}, calls: []string{"steps", "record"}, isAgain: true,
		},
		{
			name: "a switch whose first move can never pass", job: switching,
			core: core{runtimes: on(stable), workErr: hopelessError{}}, calls: []string{"steps", "record"},
			ending: &downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: "internal", Message: "internal error"},
		},
		{
			name: "a switch the person ended", job: switching, reason: downloadjob.ErrCancelled, calls: []string{"restore"},
			ending: &downloadjob.Ending{Outcome: downloadjob.StageCancelled},
		},
		{
			name: "a switch whose step failed", job: switching, reason: apperrors.ErrStepFailed, calls: []string{"restore"},
			ending: &downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: "step_failed", Message: apperrors.ErrStepFailed.Error()},
		},
		{
			name: "a switch whose app ran since its steps ended", job: switching,
			core: core{queue: downloadjob.Queue{Jobs: []downloadjob.Job{{ID: "a", Stepped: true}}}}, calls: []string{"record"}, ending: done,
		},
		{
			name: "an update whose failure was known before Core ended", job: update, calls: []string{"restore"}, ending: known,
			core: core{queue: downloadjob.Queue{Jobs: []downloadjob.Job{{ID: "a", Reason: known}}}},
		},
		{name: "the queue can't be read", job: switching, core: core{queueErr: assert.AnError}, isAgain: true},
		{name: "the runtime can't be read", job: switching, core: core{readErr: assert.AnError}, isAgain: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(
			t *testing.T,
		) {
			c := &tt.core
			concluders := map[downloadjob.Verb]conclusion.Concluder{downloadjob.VerbUpdate: c, downloadjob.VerbSwitch: c}

			err := conclusion.New(c, c, concluders, nil).Conclude(t.Context(), tt.job, cmp.Or(tt.reason, apperrors.ErrInterrupted))

			require.Equal(t, tt.isAgain, err != nil)
			assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
			assert.Equal(t, tt.calls, c.calls)
			assert.Equal(t, tt.ending, c.ending)
		})
	}
}

func TestConclude_TheStepsCannotBeWrittenYet_AreNotForgotten(
	t *testing.T,
) {
	job := downloadjob.Job{ID: "a", Namespace: stable, SwitchTo: nightly, Verb: downloadjob.VerbSwitch}
	c := &core{runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{stable: endedWell()}, stepsErr: assert.AnError}
	concluded := conclusion.New(c, c, map[downloadjob.Verb]conclusion.Concluder{downloadjob.VerbSwitch: c}, nil)

	require.ErrorIs(t, concluded.Conclude(t.Context(), job, apperrors.ErrInterrupted), assert.AnError)
	assert.Empty(t, c.calls)

	c.runtimes[stable].LastJobReturn = &domainRuntime.Return{Outcome: domainRuntime.ExecutionOutcomeCancelled}
	c.stepsErr = nil
	require.NoError(t, concluded.Conclude(t.Context(), job, apperrors.ErrInterrupted))

	assert.Equal(t, []string{"steps", "record"}, c.calls)
	assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageDone}, c.ending)
}

func TestConclude_AJobThatHasEnded_IsLeftAlone(
	t *testing.T,
) {
	c := &core{queue: downloadjob.Queue{Jobs: []downloadjob.Job{{ID: "a", Stage: downloadjob.StageCancelled}}}}
	job := downloadjob.Job{ID: "a", Namespace: stable, SwitchTo: nightly, Verb: downloadjob.VerbSwitch}
	concluders := map[downloadjob.Verb]conclusion.Concluder{downloadjob.VerbSwitch: c}

	err := conclusion.New(c, c, concluders, nil).Conclude(t.Context(), job, apperrors.ErrInterrupted)

	require.ErrorIs(t, err, apperrors.ErrDownloadFinished)
	assert.Empty(t, c.calls)
	assert.Nil(t, c.ending)
}

func TestConclude_AStateNobodyCanRead(
	t *testing.T,
) {
	unreadable := &downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: apperrors.CodeStateUnreadable, Message: apperrors.ErrStateUnreadable.Error(),
	}
	update := downloadjob.Job{ID: "a", Namespace: stable, Verb: downloadjob.VerbUpdate}
	switching := downloadjob.Job{ID: "a", Namespace: stable, SwitchTo: nightly, Verb: downloadjob.VerbSwitch}
	tests := map[string]struct {
		job     downloadjob.Job
		workErr error
		ending  *downloadjob.Ending
	}{
		"an update":                            {update, nil, unreadable},
		"an update that can't be put back yet": {update, assert.AnError, unreadable},
		"a switch":                             {switching, nil, unreadable},
		"a switch that can't be put back yet":  {switching, assert.AnError, nil},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			c := &core{readErr: apperrors.ErrStateUnreadable, workErr: tc.workErr}
			concluders := map[downloadjob.Verb]conclusion.Concluder{downloadjob.VerbUpdate: c, downloadjob.VerbSwitch: c}

			err := conclusion.New(c, c, concluders, nil).Conclude(t.Context(), tc.job, apperrors.ErrInterrupted)

			assert.Equal(t, tc.ending == nil, err != nil)
			assert.Equal(t, []string{"restore"}, c.calls)
			assert.Equal(t, tc.ending, c.ending)
		})
	}
}

func TestConclude_WhetherItWaits_IsWhatIsStoredNow(
	t *testing.T,
) {
	before := downloadjob.Job{ID: "a", Namespace: stable, SwitchTo: nightly, Verb: downloadjob.VerbSwitch, WaitingFor: stable, Stepped: true}
	now := before
	now.WaitingFor = ""
	c := &core{queue: downloadjob.Queue{Jobs: []downloadjob.Job{before}}, workErr: assert.AnError}
	concluded := conclusion.New(c, c, map[downloadjob.Verb]conclusion.Concluder{downloadjob.VerbSwitch: c}, nil)

	require.Error(t, concluded.Conclude(t.Context(), before, apperrors.ErrInterrupted))
	c.queue.Jobs[0] = now
	require.Error(t, concluded.Conclude(t.Context(), before, apperrors.ErrInterrupted))

	assert.Equal(t, []domain.Namespace{stable, ""}, c.waited)
}

type finishing struct {
	err error
}

func (f finishing) Finish(
	context.Context,
	downloadjob.Job,
) error {
	return f.err
}

func TestDone(
	t *testing.T,
) {
	done := &downloadjob.Ending{Outcome: downloadjob.StageDone}
	testCases := []struct {
		name      string
		finishers map[downloadjob.Verb]conclusion.Finisher
		want      *downloadjob.Ending
	}{
		{"nothing is left to do", nil, done},
		{"it is done", map[downloadjob.Verb]conclusion.Finisher{downloadjob.VerbInstall: finishing{}}, done},
		{"what it marks is gone", map[downloadjob.Verb]conclusion.Finisher{downloadjob.VerbInstall: finishing{apperrors.ErrNotFound}}, done},
		{"it isn't done yet", map[downloadjob.Verb]conclusion.Finisher{downloadjob.VerbInstall: finishing{assert.AnError}}, nil},
		{"a refusal isn't an end either", map[downloadjob.Verb]conclusion.Finisher{downloadjob.VerbInstall: finishing{apperrors.ErrStateViolation}}, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &core{}

			err := conclusion.New(c, c, nil, tc.finishers).Done(t.Context(), downloadjob.Job{ID: "a", Verb: downloadjob.VerbInstall})

			assert.Equal(t, tc.want == nil, err != nil)
			assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
			assert.Equal(t, tc.want, c.ending)
		})
	}
}

func TestConclude_AnInstallThatEndedWell_LeavesBehindWhatItShould(
	t *testing.T,
) {
	c := &core{runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{stable: endedWell()}}
	finishers := map[downloadjob.Verb]conclusion.Finisher{downloadjob.VerbInstall: finishing{assert.AnError}}
	job := downloadjob.Job{ID: "a", Namespace: stable, Verb: downloadjob.VerbInstall}

	require.Error(t, conclusion.New(c, c, nil, finishers).Conclude(t.Context(), job, apperrors.ErrInterrupted))

	assert.Nil(t, c.ending)
}
