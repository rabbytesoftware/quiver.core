package rest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/rest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type app struct {
	runs    int
	failing map[string]error
	calls   []string
	onAwait func()

	waitsFor map[string]domain.Namespace
}

func (a *app) call(
	name string,
) error {
	a.calls = append(a.calls, name)
	return a.failing[name]
}

func (a *app) Take(
	context.Context,
	downloadjob.Job,
) error {
	return a.call("take")
}

func (a *app) Lend(
	downloadjob.Job,
) {
	a.calls = append(a.calls, "lend")
}

func (a *app) LeaveApps(
	context.Context,
	...domain.Namespace,
) (letBack func()) {
	a.calls = append(a.calls, "leave apps")
	return func() { a.calls = append(a.calls, "let back") }
}

func (a *app) IsAtRest(
	context.Context,
	domain.Namespace,
) (bool, error) {
	return a.runs == 0, a.call("look")
}

func (a *app) RequireEnded(
	context.Context,
	domain.Namespace,
) error {
	return a.call("nothing is left")
}

func (a *app) AwaitRest(
	context.Context,
	domain.Namespace,
) error {
	a.runs--
	if a.onAwait != nil {
		a.onAwait()
	}
	return a.call("await")
}

func (a *app) AwaitClosing(
	_ context.Context,
	jobID string,
	app domain.Namespace,
) error {
	a.waitsFor[jobID] = app
	return a.call("say it waits")
}

func (a *app) EndWait(
	_ context.Context,
	jobID string,
) error {
	delete(a.waitsFor, jobID)
	return a.call("say it goes on")
}

func switchJob() downloadjob.Job {
	return downloadjob.Job{ID: "a", Namespace: "h/u/r@stable", SwitchTo: "h/u/r@nightly"}
}

func TestAwait(
	t *testing.T,
) {
	looked := []string{"take", "leave apps", "look"}
	free := slices.Concat(looked, []string{"nothing is left"})
	round := slices.Concat(looked, []string{"let back", "lend", "say it waits", "await", "say it goes on"})
	tests := []struct {
		name    string
		runs    int
		failing string
		calls   []string
	}{
		{name: "nothing runs", calls: slices.Concat(free, []string{"say it goes on"})},
		{name: "the app is open", runs: 1, calls: slices.Concat(round, free)},
		{name: "it is opened again", runs: 2, calls: slices.Concat(round, round, free)},
		{name: "a name is taken", failing: "take", calls: []string{"take"}},
		{name: "it can't be told", failing: "look", calls: slices.Concat(looked, []string{"let back"})},
		{name: "a program of an earlier run still lives", failing: "nothing is left", calls: slices.Concat(free, []string{"let back"})},
		{name: "that it waits can't be written", runs: 1, failing: "say it waits", calls: round[:6]},
		{name: "it can't be waited for", runs: 1, failing: "await", calls: round[:7]},
		{name: "that it is closed can't be written", runs: 1, failing: "say it goes on", calls: round},
		{name: "that it goes on can't be written", failing: "say it goes on", calls: slices.Concat(free, []string{"say it goes on", "let back"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			failing := map[string]error{tt.failing: assert.AnError}
			delete(failing, "")
			a := &app{runs: tt.runs, failing: failing, waitsFor: map[string]domain.Namespace{}}

			_, err := rest.Await(t.Context(), switchJob(), a, a, a)

			require.ErrorIs(t, err, failing[tt.failing])
			assert.Equal(t, tt.calls, a.calls)
		})
	}
}

func TestAwait_AfterItEnded_ItCannotBeTold(
	t *testing.T,
) {
	a := &app{runs: 1, failing: map[string]error{}, waitsFor: map[string]domain.Namespace{}}
	a.onAwait = func() { a.failing["look"] = assert.AnError }

	_, err := rest.Await(t.Context(), switchJob(), a, a, a)

	require.ErrorIs(t, err, assert.AnError)
	assert.Empty(t, a.waitsFor, "the app is closed all the same")
}

func TestAwait_WhileTheAppIsOpen_TheJobSaysSo(
	t *testing.T,
) {
	a := &app{runs: 1, failing: map[string]error{}, waitsFor: map[string]domain.Namespace{}}
	a.onAwait = func() {
		assert.Equal(t, map[string]domain.Namespace{"a": "h/u/r@stable"}, a.waitsFor)
	}

	_, err := rest.Await(t.Context(), switchJob(), a, a, a)

	require.NoError(t, err)
	assert.Empty(t, a.waitsFor)
}

func TestAwait_ItWaitedBeforeCoreEnded_TheNameStaysLent(
	t *testing.T,
) {
	a := &app{runs: 1, failing: map[string]error{}, waitsFor: map[string]domain.Namespace{}}
	job := switchJob()
	job.WaitingFor = job.Namespace

	_, err := rest.Await(t.Context(), job, a, a, a)

	require.NoError(t, err)
	assert.Equal(t, []string{"lend", "say it waits", "await", "say it goes on", "take", "leave apps", "look", "nothing is left"}, a.calls)
}
