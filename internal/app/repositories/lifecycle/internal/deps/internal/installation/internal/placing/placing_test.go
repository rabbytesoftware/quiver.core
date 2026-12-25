package placing

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

const (
	maps    = domain.Namespace("github.com/acme/maps@stable")
	server  = domain.Namespace("github.com/acme/server@stable")
	library = domain.Namespace("github.com/acme/library@stable")
)

type world struct {
	row     *domain.Arrow
	state   domain.ArrowState
	release domain.Resolved
	needs   []domain.Namespace
	leaving int
	errors  map[string]error
	calls   []string
}

func newWorld() *world {
	return &world{
		row: &domain.Arrow{
			Namespace: maps, Extends: &domain.Extends{Arrow: server.BareNamespace()}, Resolved: domain.Resolved{Ref: "v1", Commit: "c1"},
		},
		release: domain.Resolved{Ref: "v2", Commit: "c2"},
		errors:  map[string]error{},
	}
}

func (w *world) note(
	call string,
) error {
	w.calls = append(w.calls, call)
	return w.errors[call]
}

func (w *world) Get(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, error) {
	return w.row, w.errors["row"]
}

func (w *world) Advance(
	_ context.Context,
	_ domain.Namespace,
	target domain.Available,
	_ *manifest.Fetched,
) error {
	return w.note("advance to " + target.Ref)
}

func (w *world) Choose(
	context.Context,
	domain.Namespace,
) (release domain.Arrow, parent domain.Namespace, err error) {
	return domain.Arrow{Namespace: maps, Resolved: w.release}, server, w.note("choose")
}

func (w *world) Join(
	context.Context,
	domain.Namespace,
	domain.Namespace,
) (undo func(
	ctx context.Context,
) error, err error,
) {
	undo = func(
		context.Context,
	) error {
		return w.note("undo")
	}
	if w.leaving > 0 {
		w.leaving--
		return undo, apperrors.NewFamilyBusy("install", server, domain.ArrowStateUninstalling)
	}
	return undo, w.note("join")
}

func (w *world) Leave(
	context.Context,
	domain.Namespace,
) error {
	return w.note("leave")
}

func (w *world) Declared(
	*domain.Arrow,
) []domain.Namespace {
	return []domain.Namespace{library}
}

func (w *world) Needs(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return w.needs, w.errors["needs"]
}

func (w *world) GetState(
	context.Context,
	domain.Namespace,
) (domain.ArrowState, error) {
	return w.state, w.errors["state"]
}

func (w *world) Prepare(
	context.Context,
	domainRuntime.RunOrder,
) error {
	return w.note("prepare")
}

func (w *world) RequireEnded(
	context.Context,
	domain.Namespace,
) error {
	return w.errors["left"]
}

func (w *world) open(
	context.Context,
	domain.Namespace,
) (done func(), err error) {
	return func() { w.calls = append(w.calls, "closed") }, w.errors["open"]
}

func (w *world) placing() *Placing {
	return New(w, w.open, w, w, w, w)
}

func TestPlace(
	t *testing.T,
) {
	testCases := map[string]struct {
		change func(
			w *world,
		)
		want []string
		err  error
	}{
		"it moves to the release that fits": {func(*world) {}, []string{"choose", "join", "prepare", "advance to v2", "closed"}, nil},
		"it is at that release":             {func(w *world) { w.release = w.row.Resolved }, []string{"choose", "join", "prepare", "closed"}, nil},
		"its files are there":               {func(w *world) { w.state = domain.ArrowStateReady }, []string{"closed"}, nil},
		"the parent that was chosen leaves": {
			func(w *world) { w.leaving = 1 }, []string{"choose", "choose", "join", "prepare", "advance to v2", "closed"}, nil,
		},
		"no release fits": {func(w *world) { w.errors["choose"] = assert.AnError }, []string{"choose", "closed"}, assert.AnError},
		"it can't join":   {func(w *world) { w.errors["join"] = assert.AnError }, []string{"choose", "join", "closed"}, assert.AnError},
		"it could not run": {
			func(w *world) { w.errors["prepare"] = assert.AnError }, []string{"choose", "join", "prepare", "undo", "closed"}, assert.AnError,
		},
		"the row can't be moved": {
			func(w *world) { w.errors["advance to v2"] = assert.AnError }, []string{"choose", "join", "prepare", "advance to v2", "undo", "closed"}, assert.AnError,
		},
		"what it needs needs it":        {func(w *world) { w.needs = []domain.Namespace{maps} }, []string{"choose", "closed"}, deptree.ErrCyclicDependency},
		"what it needs left a program":  {func(w *world) { w.errors["left"] = apperrors.ErrProgramLeft }, []string{"choose", "closed"}, apperrors.ErrProgramLeft},
		"what it needs can't be told":   {func(w *world) { w.errors["needs"] = assert.AnError }, []string{"choose", "closed"}, assert.AnError},
		"its state can't be read":       {func(w *world) { w.errors["state"] = assert.AnError }, []string{"closed"}, assert.AnError},
		"another change of it is going": {func(w *world) { w.errors["open"] = assert.AnError }, nil, assert.AnError},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			tc.change(w)

			require.ErrorIs(t, w.placing().Place(t.Context(), domainRuntime.RunOrder{Namespace: maps}), tc.err)

			assert.Equal(t, tc.want, w.calls)
		})
	}
}

func TestExtendedBy(
	t *testing.T,
) {
	extension, whole, unread := newWorld(), newWorld(), newWorld()
	whole.row.Extends, unread.errors["row"] = nil, assert.AnError
	testCases := map[string]struct {
		given *world
		want  domain.Namespace
		err   error
	}{
		"an extension":    {extension, server.BareNamespace(), nil},
		"a whole arrow":   {whole, "", nil},
		"no row":          {&world{}, "", nil},
		"one that failed": {unread, "", assert.AnError},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			parent, err := tc.given.placing().ExtendedBy(t.Context(), maps)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, parent)
		})
	}
}

func TestRecorded(
	t *testing.T,
) {
	unread := newWorld()
	unread.errors["row"] = assert.AnError

	recorded, err := newWorld().placing().Recorded(t.Context(), maps)
	_, failed := unread.placing().Recorded(t.Context(), maps)

	require.NoError(t, err)
	assert.Equal(t, domain.Available{Ref: "v1", Commit: "c1"}, recorded)
	assert.ErrorIs(t, failed, assert.AnError)
}
