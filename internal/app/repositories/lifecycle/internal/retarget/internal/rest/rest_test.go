package rest_test

import (
	"context"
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

func TestAwait(
	t *testing.T,
) {
	round := []string{"take", "leave apps", "look", "let back", "lend", "await"}
	tests := []struct {
		name    string
		runs    int
		failing string
		calls   []string
	}{
		{name: "nothing runs", calls: []string{"take", "leave apps", "look"}},
		{name: "the app is open", runs: 1, calls: append(round[:6:6], "take", "leave apps", "look")},
		{name: "a name is taken", failing: "take", calls: []string{"take"}},
		{name: "it can't be told", failing: "look", calls: []string{"take", "leave apps", "look", "let back"}},
		{name: "it can't be waited for", runs: 1, failing: "await", calls: round},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			failing := map[string]error{tt.failing: assert.AnError}
			delete(failing, "")
			a := &app{runs: tt.runs, failing: failing}

			_, err := rest.Await(t.Context(), downloadjob.Job{ID: "a"}, a, a)

			require.ErrorIs(t, err, failing[tt.failing])
			assert.Equal(t, tt.calls, a.calls)
		})
	}
}

func TestAwait_AfterItEnded_ItCannotBeTold(
	t *testing.T,
) {
	a := &app{runs: 1, failing: map[string]error{}}
	a.onAwait = func() { a.failing["look"] = assert.AnError }

	_, err := rest.Await(t.Context(), downloadjob.Job{ID: "a"}, a, a)

	require.ErrorIs(t, err, assert.AnError)
}
