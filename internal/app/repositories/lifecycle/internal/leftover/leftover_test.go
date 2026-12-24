package leftover_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/leftover"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type rows struct {
	living  []domain.Namespace
	unread  []domain.Namespace
	listErr error
	readErr error

	needsErr error
	reread   *domainRuntime.ArrowRuntime
	fails    domain.Namespace
}

func (r rows) JobRuns(
	context.Context,
	string,
) (living, unread []domain.Namespace, err error) {
	return r.living, r.unread, r.listErr
}

func (r rows) GetRuntime(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	if ns == r.fails {
		return nil, assert.AnError
	}
	return r.reread, r.readErr
}

func (r rows) Needs(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return []domain.Namespace{"a/library@v1"}, r.needsErr
}

func TestLives(
	t *testing.T,
) {
	own, library, stranger := domain.Namespace("a/app@v1"), domain.Namespace("a/library@v1"), domain.Namespace("b/other@v1")
	ofTheJob := &domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{JobID: "job-1"}}
	lasting, passing := apperrors.ErrStateUnreadable, assert.AnError
	tests := map[string]struct {
		rows  rows
		lives bool
		err   error
	}{
		"it may need what nobody can read":       {rows{unread: []domain.Namespace{stranger}, readErr: lasting, needsErr: passing}, false, lasting},
		"it may need what can't be read yet":     {rows{unread: []domain.Namespace{stranger}, readErr: passing, needsErr: lasting}, false, passing},
		"it may need what can be read again":     {rows{unread: []domain.Namespace{stranger}, needsErr: passing}, false, nil},
		"its dependency is read the second time": {rows{unread: []domain.Namespace{library}, reread: ofTheJob}, true, nil},
		"its needs matter to nobody":             {rows{needsErr: passing}, false, nil},
		"nothing runs":                           {rows{}, false, nil},
		"a dependency is still installed":        {rows{living: []domain.Namespace{library}}, true, nil},
		"the rows can't be listed":               {rows{listErr: assert.AnError}, false, assert.AnError},
		"another arrow can't be read":            {rows{unread: []domain.Namespace{stranger}, readErr: lasting}, false, nil},
		"its own arrow can't be read":            {rows{unread: []domain.Namespace{stranger, own}, readErr: lasting}, false, lasting},
		"nor what it needs":                      {rows{unread: []domain.Namespace{own}, readErr: lasting, needsErr: passing}, false, lasting},
		"its dependency can't be read":           {rows{unread: []domain.Namespace{library}, readErr: lasting}, false, lasting},
		"its own arrow can't be read yet":        {rows{unread: []domain.Namespace{own}, readErr: passing}, false, passing},
		"its own arrow can be read meanwhile":    {rows{unread: []domain.Namespace{own}}, false, nil},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			lives, err := leftover.New(tc.rows, tc.rows).Lives(t.Context(), downloadjob.Job{ID: "job-1", Namespace: own})

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.lives, lives)
		})
	}
}

func TestRunning_NamesWhatRunsAndWaitsForWhatCannotBeReadYet(
	t *testing.T,
) {
	library, other := domain.Namespace("a/library@v1"), domain.Namespace("b/other@v1")
	ofTheJob := &domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{JobID: "job-1"}}
	tests := map[string]struct {
		rows rows
		want []domain.Namespace
		err  error
	}{
		"a step runs":                    {rows{living: []domain.Namespace{library}}, []domain.Namespace{library}, nil},
		"nothing runs":                   {rows{}, nil, nil},
		"nobody can read another":        {rows{unread: []domain.Namespace{other}, readErr: apperrors.ErrStateUnreadable}, nil, nil},
		"another can't be read yet":      {rows{unread: []domain.Namespace{other}, readErr: assert.AnError}, nil, assert.AnError},
		"another is read again and runs": {rows{unread: []domain.Namespace{library}, reread: ofTheJob}, []domain.Namespace{library}, nil},
		"another is read again":          {rows{unread: []domain.Namespace{library}}, nil, nil},
		"the rows can't be listed":       {rows{listErr: assert.AnError}, nil, assert.AnError},
		"one can't be read beside others": {
			rows{living: []domain.Namespace{"a/first@v1"}, unread: []domain.Namespace{other, library}, reread: ofTheJob, fails: other},
			[]domain.Namespace{"a/first@v1", library},
			assert.AnError,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			running, err := leftover.New(tc.rows, tc.rows).Running(t.Context(), downloadjob.Job{ID: "job-1", Namespace: "a/app@v1"})

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, running)
		})
	}
}
