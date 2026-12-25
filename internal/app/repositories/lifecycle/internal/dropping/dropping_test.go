package dropping

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	library = domain.Namespace("github.com/acme/library@v1.*")
	newer   = domain.Namespace("github.com/acme/library@v2.*")
	tools   = domain.Namespace("github.com/acme/tools@stable")
	app     = domain.Namespace("github.com/acme/app@stable")
	asked   = domain.Namespace("github.com/acme/asked@stable")
	gone    = domain.Namespace("github.com/acme/gone@stable")
)

type shelf struct {
	rows       map[domain.Namespace]domain.Arrow
	states     map[domain.Namespace]domain.ArrowState
	edges      map[domain.Namespace][]domain.Namespace
	isWanted   bool
	refused    map[string]error
	calls      []string
	from       []domain.Namespace
	stillYes   func(ctx context.Context) (bool, error)
	stage      downloadjob.Stage
	unrestored []domain.Namespace
	kept       domain.Available
}

func newShelf() *shelf {
	dropped := func(ns domain.Namespace) domain.Arrow { return domain.Arrow{Namespace: ns, Dropped: true} }
	return &shelf{
		rows: map[domain.Namespace]domain.Arrow{
			library: dropped(library),
			tools:   dropped(tools),
			app:     {Namespace: app, Resolved: domain.Resolved{Ref: "v1", Commit: "c1"}},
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

func (s *shelf) SettleNames(
	_ context.Context,
	ns domain.Namespace,
) error {
	return s.note("settle", ns)
}

func (s *shelf) GetDependents(
	_ context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return s.edges[ns], s.refused["dependents"]
}

func (s *shelf) IsWanted(
	context.Context,
	domain.Arrow,
) (bool, error) {
	return s.isWanted, s.refused["wanted"]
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
	return &manifest.Fetched{}
}

func (s *shelf) dropping() *Dropping {
	return New(Sources{
		Library: s, Rows: s, Runtime: s, Names: s, Needs: s, Keeping: s, Removal: s, Queue: s, Manifests: s,
	}, domain.OSLinuxAMD64)
}

func naming(
	ns domain.Namespace,
) *domain.Arrow {
	return &domain.Arrow{Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {Tools: []domain.DependencyEdge{{Namespace: ns}}}}}
}

func TestMark(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		lost    []domain.Namespace
		target  *domain.Arrow
		refused string
		want    []domain.Namespace
		err     error
	}{
		{"what isn't named any more", []domain.Namespace{gone, library, tools}, &domain.Arrow{}, "", []domain.Namespace{library, tools}, nil},
		{"a changed selector", []domain.Namespace{library}, naming(newer), "", []domain.Namespace{library}, nil},
		{"a selector the same row answers to", []domain.Namespace{library}, naming(library.BareNamespace()), "", nil, nil},
		{"a declaration without a selector", []domain.Namespace{library.BareNamespace()}, naming(tools), "", []domain.Namespace{library, newer}, nil},
		{"a declaration that names one of its versions now", []domain.Namespace{library.BareNamespace()}, naming(newer), "", []domain.Namespace{library}, nil},
		{"one a person asked for", []domain.Namespace{asked}, &domain.Arrow{}, "", nil, nil},
		{"a mark that can't be written", []domain.Namespace{library}, &domain.Arrow{}, "dropped", nil, assert.AnError},
		{"a library that can't be read", []domain.Namespace{library}, &domain.Arrow{}, "list", nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.rows[newer] = domain.Arrow{Namespace: newer}
			now.rows[asked] = domain.Arrow{Namespace: asked, UserInstalled: true}
			now.refused[tc.refused] = assert.AnError

			dropped, err := now.dropping().Mark(t.Context(), tc.lost, tc.target)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, dropped)
		})
	}
}

func TestYield_WhatNothingNeedsMakesWayForWhatTheTargetNames(
	t *testing.T,
) {
	yielded, replacing := "yield "+library.String(), "regain "+newer.String()
	testCases := []struct {
		name   string
		change func(now *shelf)
		want   []string
		err    error
	}{
		{"nothing needs it", func(*shelf) {}, []string{yielded, replacing}, nil},
		{"what the target names isn't installed", func(now *shelf) { now.states[newer] = domain.ArrowStateAbsent }, []string{yielded}, nil},
		{"another arrow needs it", func(now *shelf) { now.name(app, library, domain.OSLinuxAMD64) }, []string{replacing}, nil},
		{"that can't be read", func(now *shelf) { now.refused["get"] = assert.AnError }, nil, assert.AnError},
		{"the library can't be read", func(now *shelf) { now.refused["list"] = assert.AnError }, nil, assert.AnError},
		{"its names can't be moved", func(now *shelf) { now.refused["yield"] = assert.AnError }, []string{yielded}, assert.AnError},
		{"the names of what is installed can't be moved", func(now *shelf) { now.refused["regain"] = assert.AnError }, []string{yielded, replacing}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.rows[newer], now.states[newer] = domain.Arrow{Namespace: newer}, domain.ArrowStateReady
			tc.change(now)

			require.ErrorIs(t, now.dropping().Yield(t.Context(), []domain.Namespace{library}, naming(newer)), tc.err)

			assert.Equal(t, tc.want, now.calls)
		})
	}
}

func TestYield_WithNothingDropped(
	t *testing.T,
) {
	now := newShelf()
	now.refused["list"] = assert.AnError

	require.ErrorIs(t, now.dropping().Yield(t.Context(), nil, naming(newer)), assert.AnError)

	assert.Empty(t, now.calls)
}

func TestRestore_WhatTheInstalledVersionNamesHasItsNamesBack(
	t *testing.T,
) {
	regained, needed := "regain "+library.String(), "needed "+library.String()
	testCases := []struct {
		name    string
		refused string
		want    []string
		err     error
	}{
		{"all goes well", "", []string{regained, needed}, nil},
		{"its names can't be moved", "regain", []string{regained, needed}, assert.AnError},
		{"its mark can't be taken away", "needed", []string{regained, needed}, assert.AnError},
		{"the library can't be read", "list", nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			now.rows[newer] = domain.Arrow{Namespace: newer}
			now.refused[tc.refused] = assert.AnError

			require.ErrorIs(t, now.dropping().Restore(t.Context(), naming(library)), tc.err)

			assert.Equal(t, tc.want, now.calls)
			assert.Subset(t, []domain.Namespace{newer, tools, app}, now.from)
			assert.Len(t, now.from, len(tc.want)/2*3)
		})
	}
}

func TestRestore_OnlyWhatIsMarkedAndNamed(
	t *testing.T,
) {
	now := newShelf()
	now.rows[library] = domain.Arrow{Namespace: library}

	require.NoError(t, now.dropping().Restore(t.Context(), naming(library)))

	assert.Empty(t, now.calls)
}
