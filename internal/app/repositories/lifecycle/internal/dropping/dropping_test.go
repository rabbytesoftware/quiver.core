package dropping

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

const (
	library = domain.Namespace("github.com/acme/library@v1.*")
	newer   = domain.Namespace("github.com/acme/library@v2.*")
	tools   = domain.Namespace("github.com/acme/tools@stable")
	app     = domain.Namespace("github.com/acme/app@stable")
	asked   = domain.Namespace("github.com/acme/asked@stable")
	gone    = domain.Namespace("github.com/acme/gone@stable")
)

var installedAt = time.Unix(1, 0)

type shelf struct {
	rows       map[domain.Namespace]domain.Arrow
	states     map[domain.Namespace]domain.ArrowState
	needed     []domain.Namespace
	refused    map[string]error
	calls      []string
	from       []domain.Namespace
	stillYes   func(ctx context.Context) (bool, error)
	stage      downloadjob.Stage
	unrestored []domain.Namespace
	kept       domain.Available
	needs      []domain.Namespace
	target     *domain.Arrow
}

func newShelf() *shelf {
	dropped := func(ns domain.Namespace) domain.Arrow {
		return domain.Arrow{Namespace: ns, Dropped: true, InstalledAt: installedAt}
	}
	return &shelf{
		rows: map[domain.Namespace]domain.Arrow{
			library: dropped(library),
			tools:   dropped(tools),
			app:     {Namespace: app, InstalledAt: installedAt, Resolved: domain.Resolved{Ref: "v1", Commit: "c1"}},
		},
		states:  map[domain.Namespace]domain.ArrowState{library: domain.ArrowStateReady, tools: domain.ArrowStateReady, app: domain.ArrowStateReady},
		refused: map[string]error{},
	}
}

func (s *shelf) name(
	by domain.Namespace,
	dependency domain.Namespace,
	platform domain.OS,
) {
	row := s.rows[by]
	row.Targets = map[domain.OS]domain.Target{platform: {Tools: []domain.DependencyEdge{{Namespace: dependency}}}}
	s.rows[by] = row
}

func (s *shelf) note(
	call string,
	ns domain.Namespace,
) error {
	s.calls = append(s.calls, call+" "+ns.String())
	return s.refused[call]
}

func (s *shelf) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	row := s.rows[ns]
	return &row, s.refused["get"]
}

func (s *shelf) List(
	context.Context,
	*bool,
) ([]models.ArrowView, error) {
	views := []models.ArrowView{}
	for _, ns := range []domain.Namespace{library, newer, asked, tools, app} {
		row, found := s.rows[ns]
		if !found {
			continue
		}
		views = append(views, models.ArrowView{Versions: []models.VersionView{{Namespace: ns, Metadata: row}}})
	}
	return views, s.refused["list"]
}

func (s *shelf) MarkDropped(
	_ context.Context,
	ns domain.Namespace,
) error {
	return s.note("dropped", ns)
}

func (s *shelf) MarkNeeded(
	_ context.Context,
	ns domain.Namespace,
) error {
	return s.note("needed", ns)
}

func (s *shelf) GetState(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	return s.states[ns], s.refused["state of "+ns.String()]
}

func (s *shelf) YieldNames(
	_ context.Context,
	ns domain.Namespace,
) error {
	return s.note("yield", ns)
}

func (s *shelf) RegainNames(
	_ context.Context,
	ns domain.Namespace,
	from []domain.Namespace,
) error {
	s.from = append(s.from, from...)
	return s.note("regain", ns)
}

func (s *shelf) IsNeeded(
	_ context.Context,
	arrow domain.Arrow,
	_ domain.Namespace,
) (bool, error) {
	return slices.Contains(s.needed, arrow.Namespace), s.refused["who needs it"]
}

func (s *shelf) RetireAtOnce(
	_ context.Context,
	ns domain.Namespace,
	_ domain.ArrowState,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	s.stillYes = isUnneeded
	return s.note("retire", ns)
}

func (s *shelf) Queue(
	context.Context,
) (downloadjob.Queue, error) {
	return downloadjob.Queue{Jobs: []downloadjob.Job{{ID: "a", Namespace: app, Stage: s.stage}}}, s.refused["queue"]
}

func (s *shelf) Unrestored() []domain.Namespace {
	return s.unrestored
}

func (s *shelf) Installed(
	_ domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	if release != s.kept {
		return nil
	}
	return &manifest.Fetched{Needs: s.needs}
}

func (s *shelf) Target(
	domain.Namespace,
	domain.Available,
) *manifest.Fetched {
	if s.target == nil {
		return nil
	}
	return &manifest.Fetched{Arrow: s.target}
}

func (s *shelf) dropping() *Dropping {
	return New(Sources{
		Library: s, Rows: s, Runtime: s, Names: s, Keeping: s, Removal: s, Queue: s, Manifests: s,
	}, domain.OSLinuxAMD64)
}

func TestMark(
	t *testing.T,
) {
	bare := library.BareNamespace()
	testCases := []struct {
		name    string
		needed  domain.Namespace
		target  domain.Arrow
		refused string
		want    []domain.Namespace
		err     error
	}{
		{"what isn't named any more", library, domain.Arrow{}, "", []domain.Namespace{library}, nil},
		{"what isn't there", gone, domain.Arrow{}, "", nil, nil},
		{"what a person asked for", asked, domain.Arrow{}, "", nil, nil},
		{"a changed selector", library, *naming(newer), "", []domain.Namespace{library}, nil},
		{"a selector the same row answers to", library, *naming(bare), "", nil, nil},
		{"a name without a selector is one row", bare, domain.Arrow{}, "", []domain.Namespace{library}, nil},
		{"a name without a selector that has one now", bare, *naming(newer), "", []domain.Namespace{library}, nil},
		{"a mark that can't be written", library, domain.Arrow{}, "dropped", nil, assert.AnError},
		{"a library that can't be read", library, domain.Arrow{}, "list", nil, assert.AnError},
		{"a row that can't be read", library, domain.Arrow{}, "get", nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.kept = domain.Available{Ref: "none"}
			now.rows[newer], now.rows[asked] = domain.Arrow{Namespace: newer}, domain.Arrow{Namespace: asked, UserInstalled: true}
			now.name(app, tc.needed, domain.OSLinuxAMD64)
			now.refused[tc.refused] = assert.AnError

			dropped, err := now.dropping().Mark(t.Context(), app, tc.target)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, dropped)
		})
	}
}

func TestMarkBrought(
	t *testing.T,
) {
	now := newShelf()
	require.NoError(t, now.dropping().MarkBrought(t.Context(), newer))
	assert.Equal(t, []string{"dropped " + newer.String()}, now.calls)
	now.refused["dropped"] = assert.AnError

	require.ErrorIs(t, now.dropping().MarkBrought(t.Context(), newer), assert.AnError)
}

func TestDroppedBy(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		verb   downloadjob.Verb
		change func(now *shelf)
		want   []domain.Namespace
		err    error
	}{
		{"what the target doesn't name", downloadjob.VerbUpdate, func(*shelf) {}, []domain.Namespace{library}, nil},
		{"an install", downloadjob.VerbInstall, func(*shelf) {}, nil, nil},
		{"a target that isn't here yet", downloadjob.VerbUpdate, func(now *shelf) { now.target = nil }, nil, nil},
		{"what was needed before an update that was cut off", downloadjob.VerbUpdate, func(now *shelf) {
			now.kept, now.needs = domain.Available{Ref: "v1", Commit: "c1"}, []domain.Namespace{newer}
		}, []domain.Namespace{newer}, nil},
		{"what a person asked for", downloadjob.VerbUpdate, func(now *shelf) {
			now.rows[library] = domain.Arrow{Namespace: library, InstalledAt: installedAt, UserInstalled: true}
		}, nil, nil},
		{"the row is gone", downloadjob.VerbUpdate, func(now *shelf) { now.refused["get"] = apperrors.ErrNotFound }, nil, nil},
		{"the row can't be read", downloadjob.VerbUpdate, func(now *shelf) { now.refused["get"] = assert.AnError }, nil, assert.AnError},
		{"the library can't be read", downloadjob.VerbUpdate, func(now *shelf) { now.refused["list"] = assert.AnError }, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.kept, now.target = domain.Available{Ref: "none"}, naming(tools)
			now.name(app, library.BareNamespace(), domain.OSLinuxAMD64)
			now.rows[newer] = domain.Arrow{Namespace: newer}
			tc.change(now)

			dropped, err := now.dropping().DroppedBy(t.Context(), downloadjob.Job{Namespace: app, Verb: tc.verb})

			require.ErrorIs(t, err, tc.err)
			assert.ElementsMatch(t, tc.want, dropped)
		})
	}
}

func TestYield_OnlyWhatNothingNeedsMakesWay(
	t *testing.T,
) {
	yielded := "yield " + library.String()
	testCases := []struct {
		name   string
		change func(now *shelf)
		want   []string
		err    error
	}{
		{"nothing needs it", func(*shelf) {}, []string{yielded}, nil},
		{"another arrow needs it", func(now *shelf) { now.needed = []domain.Namespace{library} }, nil, nil},
		{"that can't be read", func(now *shelf) { now.refused["who needs it"] = assert.AnError }, nil, assert.AnError},
		{"its row can't be read", func(now *shelf) { now.refused["get"] = assert.AnError }, nil, assert.AnError},
		{"its names can't be moved", func(now *shelf) { now.refused["yield"] = assert.AnError }, []string{yielded}, assert.AnError},
		{"the library can't be read", func(now *shelf) { now.refused["list"] = assert.AnError }, []string{yielded}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			tc.change(now)

			require.ErrorIs(t, now.dropping().Yield(t.Context(), []domain.Namespace{library}, []domain.Namespace{gone}), tc.err)

			assert.Equal(t, tc.want, now.calls)
		})
	}
}

func TestYield_OtherVersionsMakeWayForOneThatIsNew(
	t *testing.T,
) {
	now := newShelf()
	now.rows[newer] = domain.Arrow{Namespace: newer}

	require.NoError(t, now.dropping().Yield(t.Context(), nil, []domain.Namespace{newer}))
	assert.Equal(t, []string{"yield " + library.String()}, now.calls)
	now.refused["yield"] = assert.AnError

	require.ErrorIs(t, now.dropping().Yield(t.Context(), nil, []domain.Namespace{newer}), assert.AnError)
}

func TestReturn_WhatTheTargetNeedsHasItsNames(
	t *testing.T,
) {
	throughTools := []string{"regain " + tools.String(), "regain " + library.String()}
	testCases := []struct {
		name   string
		change func(now *shelf)
		want   []string
		err    error
	}{
		{"also through another library", func(*shelf) {}, throughTools, nil},
		{"one that isn't installed", func(now *shelf) { now.states[library] = domain.ArrowStateAbsent }, throughTools[:1], nil},
		{"its state can't be read", func(now *shelf) { now.refused["state of "+tools.String()] = assert.AnError }, nil, assert.AnError},
		{"its names can't be moved", func(now *shelf) { now.refused["regain"] = assert.AnError }, throughTools[:1], assert.AnError},
		{"another one has its names", func(now *shelf) { now.refused["regain"] = wizard.ErrNameTaken }, throughTools, nil},
		{"the library can't be read", func(now *shelf) { now.refused["list"] = assert.AnError }, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.name(tools, library, domain.OSLinuxAMD64)
			now.name(library, tools, domain.OSLinuxAMD64)
			tc.change(now)

			require.ErrorIs(t, now.dropping().Return(t.Context(), *naming(tools)), tc.err)

			assert.Equal(t, tc.want, now.calls)
			assert.Empty(t, now.from)
		})
	}
}

func TestRestore_NamesComeBackFromWhatTheUpdateBrought(
	t *testing.T,
) {
	regained, needed := "regain "+library.String(), "needed "+library.String()
	testCases := []struct {
		name   string
		change func(now *shelf)
		want   []string
		from   []domain.Namespace
		err    error
	}{
		{"all goes well", func(*shelf) {}, []string{regained, needed}, []domain.Namespace{app, newer, tools}, nil},
		{"it isn't marked any more", func(now *shelf) {
			now.rows[library] = domain.Arrow{Namespace: library}
		}, []string{regained}, []domain.Namespace{app, newer, tools}, nil},
		{"its names can't be moved", func(now *shelf) { now.refused["regain"] = assert.AnError }, []string{regained}, []domain.Namespace{app, newer, tools}, assert.AnError},
		{"its mark can't be taken away", func(now *shelf) { now.refused["needed"] = assert.AnError }, []string{regained, needed}, []domain.Namespace{app, newer, tools}, assert.AnError},
		{"the library can't be read", func(now *shelf) { now.refused["list"] = assert.AnError }, nil, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.rows[newer], now.rows[asked] = domain.Arrow{Namespace: newer}, domain.Arrow{Namespace: asked}
			now.name(newer, tools, domain.OSLinuxAMD64)
			now.name(tools, library, domain.OSLinuxAMD64)
			tc.change(now)
			replaced := *naming(newer)
			replaced.Namespace = app

			require.ErrorIs(t, now.dropping().Restore(t.Context(), replaced, manifest.Fetched{Needs: []domain.Namespace{library}}), tc.err)

			assert.Equal(t, tc.want, now.calls)
			assert.Equal(t, tc.from, now.from)
		})
	}
}

func naming(
	ns domain.Namespace,
) *domain.Arrow {
	return &domain.Arrow{Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {Tools: []domain.DependencyEdge{{Namespace: ns}}}}}
}

func TestRestore_OnlyWhatMadeWayForThisUpdateAndTheNewestFirst(
	t *testing.T,
) {
	now := newShelf()
	now.rows[library] = domain.Arrow{Namespace: library, InstalledAt: installedAt, Dropped: true}
	now.rows[newer], now.states[newer] = domain.Arrow{Namespace: newer, InstalledAt: installedAt.Add(time.Hour), Dropped: true}, domain.ArrowStateReady
	now.rows[asked], now.states[asked] = domain.Arrow{Namespace: asked, InstalledAt: installedAt, Dropped: true}, domain.ArrowStateReady
	installed := manifest.Fetched{Needs: []domain.Namespace{library}, Aside: []domain.Namespace{library, newer}}

	replaced := *naming(library.BareNamespace())
	replaced.Namespace = app

	require.NoError(t, now.dropping().Restore(t.Context(), replaced, installed))

	assert.Equal(t, []string{"regain " + newer.String(), "regain " + library.String(), "needed " + library.String()}, now.calls)
	assert.Equal(t, []domain.Namespace{app, app}, now.from)
}

func TestReturn_TheNewestVersionFirst(
	t *testing.T,
) {
	now := newShelf()
	now.rows[newer], now.states[newer] = domain.Arrow{Namespace: newer, InstalledAt: installedAt.Add(time.Hour)}, domain.ArrowStateReady

	require.NoError(t, now.dropping().Return(t.Context(), *naming(library.BareNamespace())))

	assert.Equal(t, []string{"regain " + newer.String(), "regain " + library.String()}, now.calls)
}
