package dropping

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	retired = "retire github.com/acme/library@v1.*"
	kept    = "needed github.com/acme/library@v1.*"
	named   = "regain github.com/acme/library@v1.*"
	settled = "settle github.com/acme/library@v1.*"
)

func onlyLibrary() *shelf {
	now := newShelf()
	delete(now.rows, tools)
	delete(now.rows, app)
	return now
}

func TestLook_WaitsUntilNothingIsHalfDone(
	t *testing.T,
) {
	installed := domain.Available{Ref: "v1", Commit: "c1"}
	testCases := []struct {
		name   string
		change func(now *shelf)
		first  []string
		err    error
	}{
		{"nothing is half done", func(*shelf) {}, []string{retired}, nil},
		{"a job still installs", func(now *shelf) { now.stage = downloadjob.StageInstalling }, nil, nil},
		{"a manifest isn't put back yet", func(now *shelf) { now.unrestored, now.kept = []domain.Namespace{app}, installed }, nil, nil},
		{"a manifest of an earlier release was left", func(now *shelf) { now.unrestored = []domain.Namespace{app} }, []string{retired}, nil},
		{"a manifest of an arrow that is gone", func(now *shelf) { now.unrestored, now.kept = []domain.Namespace{gone}, installed }, []string{retired}, nil},
		{"the queue can't be read", func(now *shelf) { now.refused["queue"] = assert.AnError }, nil, assert.AnError},
		{"the library can't be read", func(now *shelf) { now.refused["list"] = assert.AnError }, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			delete(now.rows, tools)
			now.states[app] = domain.ArrowStateAbsent
			looking := now.dropping()
			tc.change(now)

			require.ErrorIs(t, looking.Look(t.Context()), tc.err)
			assert.Equal(t, tc.first, now.calls)
			now.stage, now.unrestored, now.refused = downloadjob.StageDone, nil, nil
			require.NoError(t, looking.Look(t.Context()))
			require.NoError(t, looking.Look(t.Context()))

			assert.Equal(t, []string{retired}, now.calls)
		})
	}
}

func TestLook_IsArmedAgain(
	t *testing.T,
) {
	now, armed := onlyLibrary(), 0
	looking := now.dropping()
	require.NoError(t, looking.Look(t.Context()))
	looking.Arm()
	looking.OnArmed(func() { armed++ })

	looking.Arm()
	require.NoError(t, looking.Look(t.Context()))

	assert.Equal(t, 1, armed)
	assert.Equal(t, []string{retired, retired}, now.calls)
}

func TestLook_WhoGoesAndWhoStays(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		change func(now *shelf)
		want   []string
	}{
		{"nothing needs it", func(*shelf) {}, []string{retired}},
		{"it isn't marked", func(now *shelf) { now.rows[library] = domain.Arrow{Namespace: library} }, []string{named}},
		{"it isn't marked and not installed", func(now *shelf) {
			now.rows[library], now.states[library] = domain.Arrow{}, domain.ArrowStateAbsent
		}, nil},
		{"it is marked and not installed", func(now *shelf) { now.states[library] = domain.ArrowStateAbsent }, nil},
		{"it is wanted", func(now *shelf) { now.isWanted = true }, []string{settled, kept}},
		{"the table names an arrow that needs it", func(now *shelf) { now.edges = map[domain.Namespace][]domain.Namespace{library: {tools}} }, []string{settled, kept}},
		{"the table names one that isn't installed", func(now *shelf) { now.edges = map[domain.Namespace][]domain.Namespace{library: {gone}} }, []string{retired}},
		{"the state of who needs it can't be read", func(now *shelf) {
			now.edges = map[domain.Namespace][]domain.Namespace{library: {gone}}
			now.refused["state of "+gone.String()] = assert.AnError
		}, []string{settled, kept}},
		{"it can't go yet", func(now *shelf) { now.refused["retire"] = assert.AnError }, []string{retired}},
		{"its row can't be read", func(now *shelf) { now.refused["get"] = assert.AnError }, nil},
		{"who wants it can't be read", func(now *shelf) { now.refused["wanted"] = assert.AnError }, nil},
		{"who needs it can't be read", func(now *shelf) { now.refused["dependents"] = assert.AnError }, nil},
		{"its state can't be read", func(now *shelf) { now.refused["state of "+library.String()] = assert.AnError }, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := onlyLibrary()
			tc.change(now)

			require.NoError(t, now.dropping().Look(t.Context()))

			assert.Equal(t, tc.want, now.calls)
		})
	}
}

func TestLook_WhoseManifestCounts(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		names    domain.Namespace
		platform domain.OS
		state    domain.ArrowState
		stays    bool
	}{
		{"an installed arrow that names it", library, domain.OSLinuxAMD64, domain.ArrowStateRunning, true},
		{"one that is being installed", library, domain.OSLinuxAMD64, domain.ArrowStateInstalling, true},
		{"one that names any version", library.BareNamespace(), domain.OSLinuxAMD64, domain.ArrowStateReady, true},
		{"one that names another selector", newer, domain.OSLinuxAMD64, domain.ArrowStateReady, false},
		{"one that names it for another system", library, domain.OSWindowsAMD64, domain.ArrowStateReady, false},
		{"one that isn't installed", library, domain.OSLinuxAMD64, domain.ArrowStateAbsent, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := newShelf()
			delete(now.rows, tools)
			now.name(app, tc.names, tc.platform)
			now.states[app] = tc.state

			require.NoError(t, now.dropping().Look(t.Context()))

			assert.Equal(t, tc.stays, assert.ObjectsAreEqual([]string{settled, kept, "regain " + app.String()}, now.calls))
			assert.Equal(t, !tc.stays, now.calls[0] == retired)
		})
	}
}

func TestLook_WhoNeedsItIsAskedAgainInItsTurn(
	t *testing.T,
) {
	now := onlyLibrary()
	require.NoError(t, now.dropping().Look(t.Context()))

	before, err := now.stillYes(t.Context())
	require.NoError(t, err)
	now.isWanted = true
	after, err := now.stillYes(t.Context())

	require.NoError(t, err)
	assert.True(t, before)
	assert.False(t, after)
}

func TestLook_StaysArmed(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		first  []string
		before func(now *shelf, looking *Dropping) (after func())
	}{
		{"while a job is carried out", nil, func(_ *shelf, looking *Dropping) func() { return looking.HoldLook() }},
		{"while its family is busy", []string{retired}, func(now *shelf, _ *Dropping) func() {
			now.refused["retire"] = &apperrors.FamilyBusyError{}
			return func() { now.refused = nil }
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := onlyLibrary()
			looking := now.dropping()
			after := tc.before(now, looking)
			require.NoError(t, looking.Look(t.Context()))
			assert.Equal(t, tc.first, now.calls)
			after()

			require.NoError(t, looking.Look(t.Context()))
			require.NoError(t, looking.Look(t.Context()))

			assert.Equal(t, append(tc.first, retired), now.calls)
		})
	}
}
