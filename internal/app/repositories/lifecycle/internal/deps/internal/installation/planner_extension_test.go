package installation

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/placing"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

type placements struct {
	release domain.Arrow
	refusal error
	joinErr error
	calls   []string
}

func (r *placements) Choose(
	context.Context,
	domain.Namespace,
) (release domain.Arrow, parent domain.Namespace, err error) {
	r.calls = append(r.calls, "choose")
	return r.release, "github.com/acme/server@stable", r.refusal
}

func (r *placements) Join(
	context.Context,
	domain.Namespace,
	domain.Namespace,
) (undo func(ctx context.Context) error, err error) {
	r.calls = append(r.calls, "join")
	return func(context.Context) error {
		r.calls = append(r.calls, "undo")
		return nil
	}, r.joinErr
}

func (r *placements) Leave(
	context.Context,
	domain.Namespace,
) error {
	r.calls = append(r.calls, "leave")
	return nil
}

func extending(
	ns domain.Namespace,
) *domain.Arrow {
	return &domain.Arrow{Namespace: ns, Resolved: recordedAt, Extends: &domain.Extends{Arrow: "github.com/acme/server", Type: "map"}}
}

type heldLook struct {
	calls   []string
	brought []domain.Namespace
	markErr error
}

func (h *heldLook) HoldLook() (release func()) {
	h.calls = append(h.calls, "held")
	return func() { h.calls = append(h.calls, "released") }
}

func (h *heldLook) MarkBrought(
	_ context.Context,
	ns domain.Namespace,
) error {
	h.brought = append(h.brought, ns)
	return h.markErr
}

func (l *library) installationWith(
	family placing.Family,
) *installation {
	return newFamilyUC(l.arrow, l.runtime, l.graph, family, &heldLook{}).installation
}

func refusingWith(
	refused error,
) func(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return func(context.Context, domainRuntime.RunOrder) error { return refused }
}

func (l *library) extending(
	record *placements,
) *domain.Arrow {
	row := extending(rollingRow)
	l.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return row, nil }
	l.arrow.AdvanceFn = func(
		_ context.Context,
		_ domain.Namespace,
		target domain.Available,
		_ *manifest.Fetched,
	) error {
		record.calls = append(record.calls, "advance to "+target.Ref)
		row.Resolved = domain.Resolved{Ref: target.Ref, Commit: target.Commit}
		return nil
	}
	return row
}

func TestPlanInstall_AnExtensionIsChosenBeforeAnythingChanges(
	t *testing.T,
) {
	newer := *extending(rollingRow)
	newer.Resolved = domain.Resolved{Ref: "v2", Commit: "c2"}
	refusal := apperrors.NewExtensionNotAccepted(rollingRow, nil)
	testCases := []struct {
		name      string
		record    *placements
		state     domain.ArrowState
		prepared  error
		want      error
		wantCalls []string
	}{
		{"the release it has", &placements{release: *extending(rollingRow)}, "", nil, nil, []string{"choose", "join"}},
		{"a newer one", &placements{release: newer}, "", nil, nil, []string{"choose", "join", "advance to v2"}},
		{"none fits", &placements{refusal: refusal}, "", nil, refusal, []string{"choose"}},
		{"a value in it isn't plain", &placements{release: newer}, "", refusal, refusal, []string{"choose", "join", "undo"}},
		{"the link cannot be written", &placements{release: newer, joinErr: assert.AnError}, "", nil, assert.AnError, []string{"choose", "join"}},
		{"another job installs it", &placements{}, domain.ArrowStateInstalling, apperrors.ErrStateViolation, apperrors.ErrStateViolation, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLibrary()
			l.states[rollingRow] = tc.state
			l.extending(tc.record)
			l.runtime.PrepareFn = refusingWith(tc.prepared)

			_, needed, err := l.installationWith(tc.record).PlanInstall(t.Context(), rollingRow, nil)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.want == nil, needed)
			assert.Equal(t, tc.wantCalls, tc.record.calls)
		})
	}
}

func TestPlanInstall_AReleaseThatCannotBeTakenLeavesTheOldLink(
	t *testing.T,
) {
	release := *extending(rollingRow)
	release.Resolved = domain.Resolved{Ref: "v2", Commit: "c2"}
	l, record := newLibrary(), &placements{release: release}
	l.extending(record)
	l.arrow.AdvanceFn = func(
		context.Context,
		domain.Namespace,
		domain.Available,
		*manifest.Fetched,
	) error {
		return assert.AnError
	}

	_, _, err := l.installationWith(record).PlanInstall(t.Context(), rollingRow, nil)

	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []string{"choose", "join", "undo"}, record.calls)
}

func answeringUnmoved(
	unmoved bool,
) func(context.Context, domain.Namespace, domain.Available) (bool, error) {
	return func(context.Context, domain.Namespace, domain.Available) (bool, error) { return unmoved, nil }
}

func TestJudge_AnExtensionIsChosenAgain(
	t *testing.T,
) {
	other := *extending(rollingRow)
	other.Resolved = domain.Resolved{Ref: "v0", Commit: "c0"}
	missing := apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, nil)
	testCases := []struct {
		name      string
		record    *placements
		unmoved   bool
		wantMoved bool
		want      error
	}{
		{"nothing changed", &placements{release: *extending(rollingRow)}, true, false, nil},
		{"its release moved, and an older one fits", &placements{release: other}, false, true, nil},
		{"its parent was changed for another version", &placements{release: other}, true, true, nil},
		{"its parent is gone", &placements{refusal: missing}, true, false, missing},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLibrary()
			l.extending(tc.record)
			l.arrow.TargetUnmovedFn = answeringUnmoved(tc.unmoved)

			_, moved, err := l.installationWith(tc.record).Judge(t.Context(), installJob())

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.wantMoved, moved)
			assert.Equal(t, "choose", tc.record.calls[0])
		})
	}
}

func TestInstallOneDep_AnExtensionIsNotInstalledForAnotherArrow(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		state domain.ArrowState
		want  error
	}{
		{"it isn't installed", domain.ArrowStateAbsent, apperrors.ErrExtensionParentMissing},
		{"its own job installs it", domain.ArrowStateInstalling, apperrors.ErrStateViolation},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l, record := newLibrary(), &placements{}
			l.extending(record)
			l.states[rollingRow] = tc.state
			l.runtime.BeginInstallFn = refusingWith(apperrors.ErrStateViolation)
			d := l.installationWith(record)

			assert.ErrorIs(t, d.installOneDep(t.Context(), installJob(), rollingRow), tc.want)
		})
	}
}

func TestCarryOut_AParentThatChangedMeanwhileIsChosenAgain(
	t *testing.T,
) {
	notAccepted := apperrors.NewExtensionNotAccepted(rollingRow, nil)
	testCases := []struct {
		name    string
		refused []error
		refusal error
		want    error
	}{
		{"another release fits", []error{notAccepted, assert.AnError}, nil, assert.AnError},
		{"none fits", []error{notAccepted}, notAccepted, notAccepted},
		{"it failed for another reason", []error{assert.AnError}, notAccepted, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l, record := newLibrary(), &placements{release: *extending(rollingRow), refusal: tc.refusal}
			l.extending(record)
			l.graph.ResolveFn = nil
			refusals := queued(tc.refused)
			l.runtime.BeginInstallFn = refusingInTurn(refusals)

			err := l.installationWith(record).CarryOut(t.Context(), installJob())

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, refusals)
		})
	}
}

func queued(
	refused []error,
) <-chan error {
	refusals := make(chan error, len(refused))
	for _, err := range refused {
		refusals <- err
	}
	return refusals
}

func refusingInTurn(
	refusals <-chan error,
) func(context.Context, domainRuntime.RunOrder) error {
	return func(context.Context, domainRuntime.RunOrder) error { return <-refusals }
}

func gainingATool(
	*domain.Arrow,
) []domain.Namespace {
	return []domain.Namespace{"github.com/acme/tool@v2.*"}
}

func TestPlanInstall_ADefaultVersionNobodyInstallsIsNotAskedAbout(
	t *testing.T,
) {
	l, record := newLibrary(), &placements{release: *extending(rollingRow)}
	l.extending(record)
	l.graph.DeclaredFn = gainingATool
	l.graph.ResolveFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (models.Plan, error) {
		if ns == "github.com/acme/tool" {
			return nil, assert.AnError
		}
		return nil, nil
	}

	_, needed, err := l.installationWith(record).PlanInstall(t.Context(), rollingRow, nil)

	require.NoError(t, err)
	assert.True(t, needed)
}

func planningOfTheTool(
	plan models.Plan,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (models.Plan, error) {
	return func(
		_ context.Context,
		ns domain.Namespace,
	) (models.Plan, error) {
		if ns != "github.com/acme/tool@v2.*" {
			return nil, nil
		}
		return plan, err
	}
}

func TestPlanInstall_ADependencyThatCannotBeResolvedChangesNothing(
	t *testing.T,
) {
	testCases := []struct {
		name string
		plan models.Plan
		err  error
		want error
	}{
		{"it cannot be read", nil, assert.AnError, assert.AnError},
		{"it needs the extension", models.Plan{{Namespace: rollingRow}}, nil, deptree.ErrCyclicDependency},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l, record := newLibrary(), &placements{release: *extending(rollingRow)}
			l.extending(record)
			l.graph.DeclaredFn = gainingATool
			l.graph.ResolveFn = planningOfTheTool(tc.plan, tc.err)

			_, _, err := l.installationWith(record).PlanInstall(t.Context(), rollingRow, nil)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, []string{"choose"}, record.calls)
		})
	}
}

const (
	newestServer = domain.Namespace("github.com/acme/server@v2.*")
	olderServer  = domain.Namespace("github.com/acme/server@v1.*")
)

type twoServers struct {
	*library
	h      *harness
	turns  *parentturn.ParentTurn
	linked domain.Namespace
}

func (s *twoServers) versions(
	context.Context,
	domain.Namespace,
) ([]domain.Arrow, error) {
	accepts := []domain.ExtensionType{{Key: "map"}}
	used := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	return []domain.Arrow{
		{Namespace: olderServer, Extensions: accepts, LastUsedAt: used},
		{Namespace: newestServer, Extensions: accepts, LastUsedAt: used.Add(time.Hour)},
	}, nil
}

func (s *twoServers) link(
	_ context.Context,
	_ domain.Namespace,
	parent domain.Namespace,
) error {
	s.linked = parent
	return nil
}

func (s *twoServers) parentOf(
	context.Context,
	domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	return s.linked, true, nil
}

func newTwoServers() *twoServers {
	s := &twoServers{library: newLibrary(), linked: olderServer}
	s.extending(&placements{})
	s.states[olderServer], s.states[newestServer] = domain.ArrowStateReady, domain.ArrowStateReady
	s.arrow.TargetUnmovedFn = answeringUnmoved(true)
	s.arrow.ParentVersionsFn = s.versions
	s.graph.LinkExtensionFn, s.graph.ParentOfFn = s.link, s.parentOf
	s.graph.ResolveFn = nil
	s.turns = parentturn.New(s.arrow, s.graph)
	accepting := admission.New(s.arrow, s.runtime, s.graph, s.turns, domain.CurrentOS())
	s.h = newFamilyUC(s.arrow, s.runtime, s.graph, accepting, &heldLook{})
	return s
}

func (s *twoServers) uninstallNewest(
	t *testing.T,
) error {
	t.Helper()
	_, _, err := s.turns.TakeToUninstall(newestServer)
	return err
}

func (s *twoServers) judge(
	t *testing.T,
) error {
	t.Helper()
	_, _, err := s.h.Judge(t.Context(), installJob())
	return err
}

func (s *twoServers) leaveThenJudge(
	t *testing.T,
) error {
	t.Helper()
	return errors.Join(s.uninstallNewest(t), s.judge(t))
}

func (s *twoServers) leaveWhileJudging(
	t *testing.T,
) error {
	t.Helper()
	var refused error
	leave := sync.OnceFunc(func() { refused = s.uninstallNewest(t) })
	s.graph.DeclaredFn = func(
		*domain.Arrow,
	) []domain.Namespace {
		leave()
		return nil
	}
	return errors.Join(s.judge(t), refused)
}

func (s *twoServers) judgeThenLeave(
	t *testing.T,
) error {
	t.Helper()
	return errors.Join(s.judge(t), s.uninstallNewest(t))
}

func TestJudge_TheUninstallOfTheParentItWouldMoveTo(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		act        func(s *twoServers, t *testing.T) error
		wantParent domain.Namespace
		wantBusy   error
	}{
		{"before the choice", (*twoServers).leaveThenJudge, olderServer, nil},
		{"between the choice and the link", (*twoServers).leaveWhileJudging, olderServer, nil},
		{"after the link", (*twoServers).judgeThenLeave, newestServer, apperrors.ErrStateViolation},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTwoServers()
			done, entered, err := s.turns.Enter(t.Context(), installJob())
			require.NoError(t, err)
			require.True(t, entered)
			defer done()

			err = tc.act(s, t)

			require.ErrorIs(t, err, tc.wantBusy)
			assert.Equal(t, tc.wantParent, s.linked)
		})
	}
}

func TestInstallOneDep_AnExtensionKeepsTheReasonOfItsRefusal(
	t *testing.T,
) {
	missing := apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{"github.com/acme/server"})
	notAccepted := apperrors.NewExtensionNotAccepted(knownDep, nil)
	testCases := map[string]error{
		apperrors.CodeExtensionParentMissing: missing,
		apperrors.CodeExtensionNotAccepted:   notAccepted,
		apperrors.CodeDependencyFailed:       assert.AnError,
	}
	for wantCode, refused := range testCases {
		t.Run(wantCode, func(t *testing.T) {
			l := newLibrary()
			l.runtime.BeginInstallFn = refusingWith(refused)

			err := l.installation().installOneDep(t.Context(), installJob(), knownDep)

			code, _, _ := apperrors.Describe(err)
			assert.Equal(t, wantCode, code)
			assert.ErrorIs(t, err, refused)
		})
	}
}

func TestInstallOneDep_OneThatIsLeavingIsWaitedFor(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		stateErr error
		waitErr  error
		begun    int
		err      error
	}{
		{"it is gone and installed anew", nil, nil, 1, nil},
		{"its state can't be read", assert.AnError, nil, 0, assert.AnError},
		{"the wait is given up", nil, context.Canceled, 0, context.Canceled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			begun := 0
			rt := installEnding(&begun)
			leaving(rt, tc.stateErr, tc.waitErr)

			err := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).installOneDep(t.Context(), installJob(), knownDep)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.begun, begun)
		})
	}
}

func leaving(
	rt *mocks.MockRuntime,
	stateErr error,
	waitErr error,
) {
	state := domain.ArrowStateUninstalling
	rt.GetStateFn = func(
		context.Context,
		domain.Namespace,
	) (domain.ArrowState, error) {
		return state, nil
	}
	rt.GetRuntimeFn = func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{State: state}, stateErr
	}
	rt.AwaitUninstalledFn = func(
		context.Context,
		domain.Namespace,
	) error {
		state = domain.ArrowStateAbsent
		return waitErr
	}
}

func installEnding(
	begun *int,
) *mocks.MockRuntime {
	return &mocks.MockRuntime{
		ListenEndedFn: func(
			context.Context,
			domain.Namespace,
		) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			ended := make(chan domainRuntime.ArrowRuntime, 1)
			ended <- domainRuntime.ArrowRuntime{}
			return ended, func() {}, nil
		},
		BeginInstallFn: func(
			context.Context,
			domainRuntime.RunOrder,
		) error {
			*begun++
			return nil
		},
	}
}

func TestCarryOut_TheLookWaitsMeanwhile(
	t *testing.T,
) {
	begun, looking := 0, &heldLook{}
	runtime := installEnding(&begun)
	begin := runtime.BeginInstallFn
	runtime.BeginInstallFn = func(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error {
		looking.calls = append(looking.calls, "begun")
		return begin(ctx, order)
	}

	uc := newFamilyUC(&mocks.MockArrow{}, runtime, &mocks.MockGraph{}, &placements{}, looking)
	require.NoError(t, uc.CarryOut(t.Context(), downloadjob.Job{Namespace: rollingRow}))

	assert.Equal(t, []string{"held", "begun", "released"}, looking.calls)
}
