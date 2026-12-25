package rowremoval_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/rowremoval"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	serverRow = domain.Namespace("github.com/acme/server@stable")
	mapsRow   = domain.Namespace("github.com/acme/maps@stable")
	skinsRow  = domain.Namespace("github.com/acme/skins@stable")
)

type libraryRow struct {
	state domain.ArrowState
	last  *domainRuntime.Return
}

type library struct {
	rows       map[domain.Namespace]libraryRow
	extensions []domain.Namespace
	listed     []domain.Arrow
	unlinked   []domain.Namespace
	listing    chan struct{}
	needing    map[domain.Namespace][]domain.Namespace
	withdrawn  []domain.Namespace
	names      hold.Hold
	removed    []domain.Namespace
	failing    string
	gone       domain.Namespace
	left       map[domain.Namespace]error
	settled    []domain.Namespace
	beside     string
	unknown    bool
	unread     bool
}

func (l *library) errorIf(
	call string,
) error {
	if l.failing != call {
		return nil
	}
	return assert.AnError
}

func (l *library) removal() rowremoval.RowRemoval {
	arrow := &mocks.MockArrow{ResolveCataloguedFn: func(
		_ context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error) {
		if l.unknown {
			return "", apperrors.ErrNotFound
		}
		return ns, nil
	}, RemoveFn: func(_ context.Context, ns domain.Namespace) error {
		l.removed = append(l.removed, ns)
		if ns == l.gone {
			return apperrors.ErrNotFound
		}
		return l.errorIf("remove")
	}, MockLibrary: mocks.MockLibrary{ListFn: l.list}}
	runtime := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if l.unread {
				return "", apperrors.ErrStateUnreadable
			}
			return l.rows[ns].state, l.errorIf("state of " + ns.String())
		},
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			row := l.rows[ns]
			return &domainRuntime.ArrowRuntime{Ref: ns, State: row.state, LastReturn: row.last, SideRun: l.sideRun()}, l.errorIf("runtime")
		},
	}
	runtime.SettleFn = func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		l.settled = append(l.settled, ns)
		return l.errorIf("settle " + ns.String())
	}
	runtime.RequireEndedFn = func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		return l.left[ns]
	}
	graph := &mocks.MockGraph{GetDependentsFn: func(_ context.Context, ns domain.Namespace) ([]domain.Namespace, error) {
		return l.needing[ns], l.errorIf("dependents")
	}, MockGraphExtensions: mocks.MockGraphExtensions{
		ExtensionsOfFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return l.extensions, l.errorIf("extensions")
		},
		UnlinkExtensionFn: func(
			_ context.Context,
			extension domain.Namespace,
		) error {
			l.unlinked = append(l.unlinked, extension)
			return l.errorIf("unlink")
		},
	}}
	keeps := keeping.New(keeping.Sources{
		Marker: arrow, States: runtime, Kinship: graph, Library: arrow, Rows: arrow, Table: graph, HasJob: noJob,
	}, domain.CurrentOS())
	l.names = hold.New()
	return rowremoval.New(arrow, graph, runtime, keeps, entrance.New(l.names, graph), l.withdraw)
}

func (l *library) list(
	context.Context,
	*bool,
) ([]models.ArrowView, error) {
	if l.listing != nil {
		<-l.listing
	}
	return l.views(), l.errorIf("list")
}

func (l *library) withdraw(
	_ context.Context,
	ns domain.Namespace,
) error {
	l.withdrawn = append(l.withdrawn, ns)
	return l.errorIf("withdraw")
}

func (l *library) sideRun() *domainRuntime.Execution {
	if l.beside == "" {
		return nil
	}
	return &domainRuntime.Execution{Method: l.beside}
}

func noJob(
	context.Context,
	domain.Namespace,
) (bool, error) {
	return false, nil
}

func (l *library) views() (views []models.ArrowView) {
	for _, row := range l.listed {
		views = append(views, models.ArrowView{Versions: []models.VersionView{{Namespace: row.Namespace, Metadata: row}}})
	}
	return views
}

func lastRun(
	method string,
	outcome domainRuntime.ExecutionOutcome,
) *domainRuntime.Return {
	return &domainRuntime.Return{Method: method, Outcome: outcome}
}

func TestRowRemoval_OnlyOfWhatIsNotInstalled(
	t *testing.T,
) {
	failed := lastRun(domain.MethodUninstall, domainRuntime.ExecutionOutcomeFailed)
	stillInstalled := apperrors.NewAffectedArrows(apperrors.ErrArrowInstalled, []domain.Namespace{serverRow})
	testCases := []struct {
		name string
		row  libraryRow
		want error
	}{
		{"absent", libraryRow{domain.ArrowStateAbsent, nil}, nil},
		{"removed", libraryRow{domain.ArrowStateRemoved, nil}, nil},
		{"never run", libraryRow{}, nil},
		{"ready", libraryRow{domain.ArrowStateReady, nil}, stillInstalled},
		{"outdated", libraryRow{domain.ArrowStateOutdated, nil}, stillInstalled},
		{"detached", libraryRow{domain.ArrowStateDetached, nil}, stillInstalled},
		{"uninstalling again", libraryRow{domain.ArrowStateUninstalling, failed}, stillInstalled},
		{"running", libraryRow{domain.ArrowStateRunning, nil}, apperrors.ErrStateViolation},
		{"installing", libraryRow{domain.ArrowStateInstalling, nil}, apperrors.ErrStateViolation},
		{"ready after a failed uninstall", libraryRow{domain.ArrowStateReady, failed}, nil},
		{"outdated after a failed uninstall", libraryRow{domain.ArrowStateOutdated, failed}, nil},
		{
			"ready after another failed method",
			libraryRow{domain.ArrowStateReady, lastRun(domain.MethodExecute, domainRuntime.ExecutionOutcomeFailed)},
			stillInstalled,
		},
		{
			"ready although its uninstall ended well",
			libraryRow{domain.ArrowStateReady, lastRun(domain.MethodUninstall, domainRuntime.ExecutionOutcomeSuccess)},
			stillInstalled,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			library := &library{rows: map[domain.Namespace]libraryRow{serverRow: tc.row}}

			err := library.removal().Remove(t.Context(), serverRow)

			requireRefusal(t, tc.want, err)
			assert.Equal(t, tc.want == nil, len(library.removed) == 1)
		})
	}
}

func requireRefusal(
	t *testing.T,
	want error,
	got error,
) {
	t.Helper()
	wantCode, wantSentence, wantDetail := apperrors.Describe(want)
	code, sentence, detail := apperrors.Describe(got)
	assert.Equal(t, want == nil, got == nil)
	assert.Equal(t, wantCode, code)
	assert.Equal(t, wantSentence, sentence)
	assert.Equal(t, wantDetail, detail)
}

func TestRowRemoval_AnInstalledExtensionKeepsTheParent(
	t *testing.T,
) {
	library := &library{
		rows: map[domain.Namespace]libraryRow{
			mapsRow:  {domain.ArrowStateReady, lastRun(domain.MethodUninstall, domainRuntime.ExecutionOutcomeFailed)},
			skinsRow: {domain.ArrowStateInstalling, nil},
		},
		extensions: []domain.Namespace{mapsRow, skinsRow, "github.com/acme/idle@stable"},
	}

	err := library.removal().Remove(t.Context(), serverRow)

	requireRefusal(t, apperrors.NewAffectedArrows(apperrors.ErrArrowInstalled, []domain.Namespace{mapsRow, skinsRow}), err)
	assert.Empty(t, library.removed)
}

func TestRowRemoval_TakesTheRowsOfItsExtensions(
	t *testing.T,
) {
	library := &library{
		extensions: []domain.Namespace{mapsRow, skinsRow},
	}

	err := library.removal().Remove(t.Context(), serverRow)

	assert.NoError(t, err)
	assert.Equal(t, []domain.Namespace{mapsRow, skinsRow, serverRow}, library.withdrawn)
	assert.Equal(t, []domain.Namespace{mapsRow, skinsRow, serverRow}, library.removed)
}

func TestRowRemoval_AnExtensionWithoutARowKeepsNobody(
	t *testing.T,
) {
	library := &library{extensions: []domain.Namespace{mapsRow, skinsRow}, gone: mapsRow}

	assert.NoError(t, library.removal().Remove(t.Context(), serverRow))
	assert.Equal(t, []domain.Namespace{mapsRow, skinsRow, serverRow}, library.removed)
}

func TestRowRemoval_StopsAtWhatItCannotReadOrRemove(
	t *testing.T,
) {
	testCases := []struct {
		failing     string
		wantRemoved []domain.Namespace
	}{
		{"extensions", nil},
		{"list", nil},
		{"state of " + serverRow.String(), nil},
		{"state of " + mapsRow.String(), nil},
		{"runtime", nil},
		{"settle " + serverRow.String(), nil},
		{"settle " + mapsRow.String(), nil},
		{"remove", []domain.Namespace{mapsRow}},
	}
	for _, tc := range testCases {
		t.Run(tc.failing, func(t *testing.T) {
			failed := lastRun(domain.MethodUninstall, domainRuntime.ExecutionOutcomeFailed)
			library := &library{
				rows:       map[domain.Namespace]libraryRow{serverRow: {domain.ArrowStateReady, failed}},
				extensions: []domain.Namespace{mapsRow},
				failing:    tc.failing,
			}

			err := library.removal().Remove(t.Context(), serverRow)

			assert.ErrorIs(t, err, assert.AnError)
			assert.Equal(t, tc.wantRemoved, library.removed)
		})
	}
}

func TestRowRemoval_WhatOthersNeedStaysWithTheWholeFamily(
	t *testing.T,
) {
	const siteRow = domain.Namespace("github.com/acme/site@stable")
	testCases := []struct {
		name        string
		needing     map[domain.Namespace][]domain.Namespace
		wantNamed   []domain.Namespace
		wantRemoved []domain.Namespace
	}{
		{"another arrow needs an extension", map[domain.Namespace][]domain.Namespace{mapsRow: {siteRow}}, []domain.Namespace{siteRow}, nil},
		{"another arrow needs the parent", map[domain.Namespace][]domain.Namespace{serverRow: {mapsRow, siteRow}}, []domain.Namespace{siteRow}, nil},
		{"an extension needs its parent", map[domain.Namespace][]domain.Namespace{serverRow: {mapsRow}}, nil, []domain.Namespace{mapsRow, skinsRow, serverRow}},
		{"an extension needs another", map[domain.Namespace][]domain.Namespace{mapsRow: {skinsRow}}, nil, []domain.Namespace{mapsRow, skinsRow, serverRow}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := &library{extensions: []domain.Namespace{mapsRow, skinsRow}, needing: tc.needing}

			err := l.removal().Remove(t.Context(), serverRow)

			assert.Equal(t, tc.wantRemoved, l.removed)
			assert.Equal(t, tc.wantNamed == nil, err == nil)
			if tc.wantNamed == nil {
				return
			}
			_, _, detail := apperrors.Describe(err)
			_, _, want := apperrors.Describe(apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, tc.wantNamed))
			assert.Equal(t, want, detail)
		})
	}
}

func TestRowRemoval_AProgramThatIsLeftKeepsTheWholeFamily(
	t *testing.T,
) {
	for _, row := range []domain.Namespace{serverRow, mapsRow} {
		t.Run(row.String(), func(t *testing.T) {
			l := &library{
				extensions: []domain.Namespace{skinsRow, mapsRow},
				left:       map[domain.Namespace]error{row: apperrors.NewProgramLeft(row, 5000)},
			}

			err := l.removal().Remove(t.Context(), serverRow)

			requireRefusal(t, apperrors.NewProgramLeft(row, 5000), err)
			assert.Empty(t, l.removed)
			assert.Contains(t, l.settled, row)
		})
	}
}

func TestRowRemoval_AnotherVersionOfTheParentKeepsItsExtensions(
	t *testing.T,
) {
	extends := &domain.Extends{Arrow: serverRow.BareNamespace()}
	listed := []domain.Arrow{{Namespace: serverRow}, {Namespace: serverRow.WithRef("v1.*")}, {Namespace: mapsRow, Extends: extends}, {Namespace: skinsRow, Extends: extends}}
	testCases := []struct {
		name     string
		state    domain.ArrowState
		failing  string
		removed  []domain.Namespace
		unlinked []domain.Namespace
		err      error
	}{
		{"the one that was linked loses its link", domain.ArrowStateAbsent, "", []domain.Namespace{serverRow}, []domain.Namespace{mapsRow}, nil},
		{"the link can't be taken away", domain.ArrowStateAbsent, "unlink", nil, []domain.Namespace{mapsRow}, assert.AnError},
		{"one that is installed refuses", domain.ArrowStateReady, "", nil, nil, apperrors.ErrArrowInstalled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := &library{listed: listed, extensions: []domain.Namespace{mapsRow}, failing: tc.failing, rows: map[domain.Namespace]libraryRow{mapsRow: {tc.state, nil}}}

			assert.ErrorIs(t, l.removal().Remove(t.Context(), serverRow), tc.err)

			assert.Equal(t, tc.removed, l.removed)
			assert.Equal(t, tc.unlinked, l.unlinked)
		})
	}
}

func TestRowRemoval_OneThatWasOnlyAddedGoesUnlessAnotherArrowNeedsIt(
	t *testing.T,
) {
	const siteRow = domain.Namespace("github.com/acme/site@stable")
	listed := []domain.Arrow{{Namespace: serverRow}, {Namespace: mapsRow, Extends: &domain.Extends{Arrow: serverRow.BareNamespace()}}}
	needed := &library{listed: listed, needing: map[domain.Namespace][]domain.Namespace{mapsRow: {siteRow}}}
	free := &library{listed: listed}

	assert.ErrorIs(t, needed.removal().Remove(t.Context(), serverRow), apperrors.ErrDependentsExist)
	assert.NoError(t, free.removal().Remove(t.Context(), serverRow))

	assert.Empty(t, needed.removed)
	assert.Equal(t, []domain.Namespace{mapsRow, serverRow}, free.removed)
}

func TestRowRemoval_WhoseStateCannotBeReadTakesOnlyExtensionsNobodyNeeds(
	t *testing.T,
) {
	const siteRow = domain.Namespace("github.com/acme/site@stable")
	testCases := []struct {
		name    string
		needing map[domain.Namespace][]domain.Namespace
		err     error
		removed []domain.Namespace
	}{
		{"the arrow itself is needed", map[domain.Namespace][]domain.Namespace{serverRow: {siteRow}}, nil, []domain.Namespace{mapsRow, serverRow}},
		{"an extension is needed", map[domain.Namespace][]domain.Namespace{mapsRow: {siteRow}}, apperrors.ErrDependentsExist, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := &library{
				extensions: []domain.Namespace{mapsRow}, needing: tc.needing,
				left: map[domain.Namespace]error{serverRow: apperrors.ErrStateUnreadable},
			}

			assert.ErrorIs(t, l.removal().Remove(t.Context(), serverRow), tc.err)

			assert.Equal(t, tc.removed, l.removed)
		})
	}
}

func TestRowRemoval_OneVersionAfterTheOther(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		l := &library{listing: make(chan struct{})}
		removal := l.removal()
		ended := make(chan error, 2)
		go func() { ended <- removal.Remove(t.Context(), serverRow) }()
		go func() { ended <- removal.Remove(t.Context(), serverRow.WithRef("v1.*")) }()
		l.listing <- struct{}{}
		synctest.Wait()
		assert.Len(t, ended, 1)
		assert.Len(t, l.removed, 1)

		l.listing <- struct{}{}

		assert.NoError(t, <-ended)
		assert.NoError(t, <-ended)
	})
}

func TestRowRemoval_WhoGivesUpWaitingRemovesNothing(
	t *testing.T,
) {
	gone, giveUp := context.WithCancel(t.Context())
	giveUp()
	l := &library{}

	assert.ErrorIs(t, l.removal().Remove(gone, serverRow), context.Canceled)

	assert.Empty(t, l.removed)
}

func TestRowRemoval_WhatIsRefusedBeforeAnythingIsRemoved(
	t *testing.T,
) {
	const siteRow = domain.Namespace("github.com/acme/site@stable")
	needed := map[domain.Namespace][]domain.Namespace{serverRow: {siteRow}}
	testCases := map[string]struct {
		given     *library
		want      error
		withdrawn []domain.Namespace
	}{
		"it is in no catalog":             {&library{unknown: true}, apperrors.ErrNotFound, nil},
		"a method runs beside it":         {&library{beside: "backup"}, apperrors.ErrMethodRunning, nil},
		"its last run can't be settled":   {&library{failing: "settle " + serverRow.String(), needing: needed}, assert.AnError, nil},
		"nobody can say who needs it":     {&library{failing: "dependents"}, assert.AnError, nil},
		"its job can't be taken back":     {&library{failing: "withdraw"}, assert.AnError, []domain.Namespace{serverRow}},
		"it can be read and it is needed": {&library{needing: needed}, apperrors.ErrDependentsExist, nil},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			assert.ErrorIs(t, tc.given.removal().Remove(t.Context(), serverRow), tc.want)

			assert.Empty(t, tc.given.removed)
			assert.Equal(t, tc.withdrawn, tc.given.withdrawn)
		})
	}
}

func TestRowRemoval_AStateNobodyCanReadKeepsNoRow(
	t *testing.T,
) {
	const siteRow = domain.Namespace("github.com/acme/site@stable")
	testCases := map[string]string{
		"it is only unreadable":       "",
		"it can't be settled as well": "settle " + serverRow.String(),
	}
	for name, failing := range testCases {
		t.Run(name, func(t *testing.T) {
			l := &library{unread: true, failing: failing, needing: map[domain.Namespace][]domain.Namespace{serverRow: {siteRow}}}

			assert.NoError(t, l.removal().Remove(t.Context(), serverRow))

			assert.Equal(t, []domain.Namespace{serverRow}, l.removed)
		})
	}
}

func TestRowRemoval_AnExtensionASwitchHoldsKeepsTheWholeFamily(
	t *testing.T,
) {
	l := &library{extensions: []domain.Namespace{mapsRow}}
	removal := l.removal()
	give, err := l.names.Take(t.Context(), mapsRow)
	assert.NoError(t, err)

	assert.ErrorIs(t, removal.Remove(t.Context(), serverRow), apperrors.ErrStateViolation)
	assert.Empty(t, l.removed)

	give()
	assert.NoError(t, removal.Remove(t.Context(), serverRow))
	assert.Equal(t, []domain.Namespace{mapsRow, serverRow}, l.removed)
}
