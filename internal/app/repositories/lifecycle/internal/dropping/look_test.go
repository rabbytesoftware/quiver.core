package dropping

import (
	"testing"
	"time"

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
	needed := func(now *shelf) { now.needed = []domain.Namespace{library} }
	testCases := []struct {
		name   string
		change func(now *shelf)
		want   []string
	}{
		{"nothing needs it", func(*shelf) {}, []string{retired}},
		{"it isn't marked", func(now *shelf) { now.rows[library] = domain.Arrow{Namespace: library} }, []string{named}},
		{"it isn't marked and not installed", func(now *shelf) {
			now.rows[library], now.states[library] = domain.Arrow{Namespace: library}, domain.ArrowStateAbsent
		}, nil},
		{"it is marked and not installed", func(now *shelf) { now.states[library] = domain.ArrowStateAbsent }, nil},
		{"something needs it", needed, []string{named, kept}},
		{"something needs it, and its names can't be moved", func(now *shelf) {
			needed(now)
			now.refused["regain"] = assert.AnError
		}, []string{named}},
		{"it can't go yet", func(now *shelf) { now.refused["retire"] = assert.AnError }, []string{retired}},
		{"its family is busy", func(now *shelf) { now.refused["retire"] = &apperrors.FamilyBusyError{} }, []string{retired}},
		{"its row can't be read", func(now *shelf) { now.refused["get"] = assert.AnError }, nil},
		{"who needs it can't be read", func(now *shelf) { now.refused["who needs it"] = assert.AnError }, nil},
		{"its state can't be read", func(now *shelf) { now.refused["state of "+library.String()] = assert.AnError }, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := onlyLibrary()
			tc.change(now)
			looking := now.dropping()

			require.NoError(t, looking.Look(t.Context()))
			require.NoError(t, looking.Look(t.Context()))

			assert.Equal(t, tc.want, now.calls)
		})
	}
}

func TestLook_NamesAreTakenBackFromWhoGoesAndFromWhoNeedsIt(
	t *testing.T,
) {
	now := newShelf()
	now.rows[library], now.needed = domain.Arrow{Namespace: library, InstalledAt: installedAt.Add(time.Hour)}, []domain.Namespace{library}
	now.rows[asked] = domain.Arrow{Namespace: asked}
	now.name(app, library, domain.OSLinuxAMD64)

	require.NoError(t, now.dropping().Look(t.Context()))

	assert.Equal(t, []string{named, "retire " + tools.String(), "regain " + app.String()}, now.calls)
	assert.Equal(t, []domain.Namespace{tools, app, tools}, now.from)
}

func TestLook_WhoNeedsItIsAskedAgainInItsTurn(
	t *testing.T,
) {
	now := onlyLibrary()
	require.NoError(t, now.dropping().Look(t.Context()))

	before, err := now.stillYes(t.Context())
	require.NoError(t, err)
	now.needed = []domain.Namespace{library}
	after, err := now.stillYes(t.Context())

	require.NoError(t, err)
	assert.True(t, before)
	assert.False(t, after)
}

func TestLook_WaitsWhileAJobIsCarriedOut(
	t *testing.T,
) {
	now := onlyLibrary()
	looking := now.dropping()
	release := looking.HoldLook()
	require.NoError(t, looking.Look(t.Context()))
	require.Empty(t, now.calls)
	release()

	require.NoError(t, looking.Look(t.Context()))

	assert.Equal(t, []string{retired}, now.calls)
}
