package answer

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const game = domain.Namespace("github.com/acme/game@stable")

type world struct {
	job        *downloadjob.Job
	runtime    *domainRuntime.ArrowRuntime
	isRecorded bool
	errors     map[string]error
	awaited    []string
}

func (w *world) Find(
	context.Context,
	domain.Namespace,
) (downloadjob.Job, bool, error) {
	if w.job == nil {
		return downloadjob.Job{}, false, w.errors["queue"]
	}
	return *w.job, true, w.errors["queue"]
}

func (w *world) GetRuntime(
	context.Context,
	domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return w.runtime, w.errors["runtime"]
}

func (w *world) awaitEnd(
	_ context.Context,
	jobID string,
) (isRecorded bool, err error) {
	w.awaited = append(w.awaited, jobID)
	if w.isRecorded {
		w.job = nil
	}
	return w.isRecorded, w.errors["end"]
}

func jobOf(
	verb downloadjob.Verb,
	stage downloadjob.Stage,
) *downloadjob.Job {
	return &downloadjob.Job{ID: "a", Namespace: game, Verb: verb, Stage: stage}
}

func at(
	state domain.ArrowState,
	lastJob string,
) *domainRuntime.ArrowRuntime {
	return &domainRuntime.ArrowRuntime{Ref: game, State: state, LastJobReturn: &domainRuntime.Return{JobID: lastJob}}
}

func switchTo(
	selector string,
) downloadjob.Job {
	return downloadjob.Job{ID: "a", Namespace: game, Verb: downloadjob.VerbSwitch, SwitchTo: game.WithRef(selector)}
}

func TestTo_OneJobForAnArrow(
	t *testing.T,
) {
	const install, update = downloadjob.VerbInstall, downloadjob.VerbUpdate
	const waits, works = downloadjob.StageQueued, downloadjob.StageInstalling
	beta := switchTo("beta")
	testCases := map[string]struct {
		given   world
		asked   downloadjob.Job
		want    downloadjob.Job
		found   bool
		err     error
		awaited []string
	}{
		"there is none":           {asked: *jobOf(update, "")},
		"the same is there":       {given: world{job: jobOf(update, waits)}, asked: *jobOf(update, ""), want: *jobOf(update, waits), found: true},
		"the same switch":         {given: world{job: &beta}, asked: switchTo("BETA"), want: beta, found: true},
		"another switch":          {given: world{job: &beta}, asked: switchTo("nightly"), err: apperrors.ErrStateViolation},
		"an update beside switch": {given: world{job: &beta}, asked: *jobOf(update, ""), err: apperrors.ErrStateViolation},
		"a switch beside update":  {given: world{job: jobOf(update, waits)}, asked: beta, err: apperrors.ErrStateViolation},
		"it isn't installed yet": {
			given: world{job: jobOf(install, works), runtime: at(domain.ArrowStateInstalling, "")}, asked: *jobOf(update, ""),
			want: *jobOf(install, works), found: true,
		},
		"nothing is known of it": {given: world{job: jobOf(install, waits)}, asked: *jobOf(update, ""), want: *jobOf(install, waits), found: true},
		"an install adds what is missing": {
			given: world{job: jobOf(install, waits), runtime: at(domain.ArrowStateReady, "")}, asked: *jobOf(update, ""), err: apperrors.ErrStateViolation,
		},
		"its steps are over": {
			given: world{job: jobOf(install, works), runtime: at(domain.ArrowStateReady, "a"), isRecorded: true}, asked: *jobOf(update, ""),
			awaited: []string{"a"},
		},
		"its end can't be recorded now": {
			given: world{job: jobOf(install, works), runtime: at(domain.ArrowStateReady, "a")}, asked: *jobOf(update, ""),
			err: apperrors.ErrStateViolation, awaited: []string{"a"},
		},
		"nobody waits for its end any more": {
			given: world{job: jobOf(install, works), runtime: at(domain.ArrowStateReady, "a"), errors: map[string]error{"end": context.Canceled}},
			asked: *jobOf(update, ""), err: context.Canceled, awaited: []string{"a"},
		},
		"the queue can't be read":   {given: world{errors: map[string]error{"queue": assert.AnError}}, asked: *jobOf(update, ""), err: assert.AnError},
		"the runtime can't be read": {given: world{job: jobOf(install, works), errors: map[string]error{"runtime": assert.AnError}}, asked: *jobOf(update, ""), err: assert.AnError},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			job, found, err := New(&tc.given, &tc.given, tc.given.awaitEnd).To(t.Context(), tc.asked)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, job)
			assert.Equal(t, tc.found, found)
			assert.Equal(t, tc.awaited, tc.given.awaited)
		})
	}
}

func TestWaitingFor(
	t *testing.T,
) {
	assert.Equal(t, "waiting for its install", WaitingFor(*jobOf(downloadjob.VerbInstall, "")))
	assert.Equal(t, "waiting for its switch to beta", WaitingFor(switchTo("beta")))
}
