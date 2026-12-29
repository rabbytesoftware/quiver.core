package deps

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	parentNs = domain.Namespace("github.com/user/app@stable")
	themeNs  = domain.Namespace("github.com/user/theme@stable")
	addonNs  = domain.Namespace("github.com/user/addon@stable")
	otherNs  = domain.Namespace("github.com/user/other@stable")
)

type family struct {
	states      map[domain.Namespace]domain.ArrowState
	placed      []domain.Namespace
	others      []domain.Namespace
	stays       map[domain.Namespace]bool
	uninstalled []domain.Namespace
	listenErr   error
	needed      map[domain.Namespace]domain.Namespace
	stopped     []domain.Namespace
	ended       chan domainRuntime.ArrowRuntime
	silent      bool
}

func (f *family) harness() *harness {
	f.ended = make(chan domainRuntime.ArrowRuntime, 1)
	graph := &mocks.MockGraph{
		ExtensionsOfFn: func(_ context.Context, ns domain.Namespace) ([]domain.Namespace, error) {
			if ns != parentNs {
				return nil, nil
			}
			return append([]domain.Namespace{}, f.placed...), nil
		},
		GetDependentsFn: func(_ context.Context, ns domain.Namespace) ([]domain.Namespace, error) {
			if user := f.needed[ns]; user != "" {
				return []domain.Namespace{user}, nil
			}
			if ns != parentNs {
				return nil, nil
			}
			return append(append([]domain.Namespace{}, f.placed...), f.others...), nil
		},
		HasDependentsFn: func(_ context.Context, ns, _ domain.Namespace) (bool, error) {
			return f.needed[ns] != "" || ns == parentNs && len(f.placed)+len(f.others) > 0, nil
		},
		ReleaseExtensionFn: func(_ context.Context, extension domain.Namespace) error {
			var left []domain.Namespace
			for _, ns := range f.placed {
				if ns != extension {
					left = append(left, ns)
				}
			}
			f.placed = left
			return nil
		},
	}
	runtime := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) { return f.states[ns], nil },
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return f.ended, func() {}, f.listenErr
		},
		BeginStopFn: func(_ context.Context, ns domain.Namespace) error {
			f.stopped = append(f.stopped, ns)
			f.end(ns, domain.ArrowStateReady)
			return nil
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			f.uninstalled = append(f.uninstalled, ns)
			if f.stays[ns] {
				f.end(ns, domain.ArrowStateReady)
				return nil
			}
			f.end(ns, domain.ArrowStateAbsent)
			return nil
		},
	}
	arrow := &mocks.MockArrow{ResolveCataloguedFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) { return ns, nil }}
	return newUC(arrow, runtime, graph)
}

func (f *family) end(
	ns domain.Namespace,
	state domain.ArrowState,
) {
	f.states[ns] = state
	if ns == parentNs || f.silent {
		return
	}
	f.ended <- domainRuntime.ArrowRuntime{Ref: ns, State: state}
}

func TestUninstall_TakesTheExtensionsFirst(
	t *testing.T,
) {
	f := &family{placed: []domain.Namespace{themeNs, addonNs}, states: map[domain.Namespace]domain.ArrowState{
		parentNs: domain.ArrowStateReady, themeNs: domain.ArrowStateReady, addonNs: domain.ArrowStateRunning,
	}}

	require.NoError(t, f.harness().Uninstall(context.Background(), parentNs, nil))

	assert.Equal(t, []domain.Namespace{themeNs, addonNs, parentNs}, f.uninstalled)
}

func TestUninstall_AnExtensionThatIsGoneHoldsNothing(
	t *testing.T,
) {
	f := &family{placed: []domain.Namespace{themeNs}, states: map[domain.Namespace]domain.ArrowState{parentNs: domain.ArrowStateReady}}

	require.NoError(t, f.harness().Uninstall(context.Background(), parentNs, nil))

	assert.Equal(t, []domain.Namespace{parentNs}, f.uninstalled)
}

func TestUninstall_StopsAtTheFirstThatStays(
	t *testing.T,
) {
	f := &family{
		placed: []domain.Namespace{themeNs, addonNs, otherNs},
		stays:  map[domain.Namespace]bool{addonNs: true},
		states: map[domain.Namespace]domain.ArrowState{
			parentNs: domain.ArrowStateReady, themeNs: domain.ArrowStateReady, addonNs: domain.ArrowStateReady, otherNs: domain.ArrowStateReady,
		},
	}

	err := f.harness().Uninstall(context.Background(), parentNs, nil)

	code, _, detail := apperrors.Describe(err)
	assert.Equal(t, "extension_removal_failed", code)
	assert.Equal(t, map[string]any{
		"namespaces": []string{addonNs.String()}, "removed": []domain.Namespace{themeNs}, "message": "cannot uninstall: arrow is ready",
	}, detail)
	assert.Equal(t, []domain.Namespace{themeNs, addonNs}, f.uninstalled)
}

func TestUninstall_NeededByAnother_KeepsItsExtensions(
	t *testing.T,
) {
	f := &family{placed: []domain.Namespace{themeNs}, others: []domain.Namespace{otherNs}, states: map[domain.Namespace]domain.ArrowState{
		parentNs: domain.ArrowStateReady, themeNs: domain.ArrowStateReady,
	}}

	err := f.harness().Uninstall(context.Background(), parentNs, nil)

	assert.ErrorIs(t, err, apperrors.ErrDependentsExist)
	assert.Empty(t, f.uninstalled)
}

func TestUninstall_ARunningParent_KeepsItsExtensions(
	t *testing.T,
) {
	f := &family{placed: []domain.Namespace{themeNs}, states: map[domain.Namespace]domain.ArrowState{
		parentNs: domain.ArrowStateRunning, themeNs: domain.ArrowStateReady,
	}}

	require.Error(t, f.harness().Uninstall(context.Background(), parentNs, nil))

	assert.Empty(t, f.uninstalled)
}

func TestUninstall_ExtensionErrors(
	t *testing.T,
) {
	boom := errors.New("disk")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	testCases := []struct {
		name   string
		ctx    context.Context
		spoil  func(f *family, h *harness)
		want   error
		silent bool
	}{
		{name: "nobody listens", ctx: context.Background(), spoil: func(f *family, _ *harness) { f.listenErr = boom }, want: boom},
		{name: "the caller leaves", ctx: cancelled, spoil: func(*family, *harness) {}, want: context.Canceled, silent: true},
		{name: "the extensions can't be read", ctx: context.Background(), spoil: func(_ *family, h *harness) {
			h.deps.graph.(*mocks.MockGraph).ExtensionsOfFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) { return nil, boom }
		}, want: boom},
		{name: "the dependents can't be read", ctx: context.Background(), spoil: func(_ *family, h *harness) {
			h.deps.graph.(*mocks.MockGraph).GetDependentsFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) { return nil, boom }
		}, want: boom},
		{name: "the state of an extension can't be read", ctx: context.Background(), spoil: func(_ *family, h *harness) {
			h.deps.runtime.(*mocks.MockRuntime).GetStateFn = func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
				if ns == themeNs {
					return "", boom
				}
				return domain.ArrowStateReady, nil
			}
		}, want: boom},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := &family{silent: tc.silent, placed: []domain.Namespace{themeNs}, states: map[domain.Namespace]domain.ArrowState{
				parentNs: domain.ArrowStateReady, themeNs: domain.ArrowStateReady,
			}}
			h := f.harness()
			tc.spoil(f, h)

			assert.ErrorIs(t, h.Uninstall(tc.ctx, parentNs, nil), tc.want)
			assert.NotContains(t, f.uninstalled, parentNs)
		})
	}
}

func TestInstall_AsksForTheParentBeforeItsDependencies(
	t *testing.T,
) {
	arrow := &mocks.MockArrow{
		ResolveCataloguedFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) { return ns, nil },
		ExistsFn:            func(context.Context, domain.Namespace) (bool, error) { return true, nil },
		GetFn: func(context.Context, domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: themeNs, Extending: domain.Extending{Extends: &domain.Extends{Arrow: parentNs.BareNamespace(), Type: "theme"}}}, nil
		},
	}
	h := newUC(arrow, &mocks.MockRuntime{}, &mocks.MockGraph{})

	_, err := h.Install(context.Background(), themeNs, nil)

	assert.ErrorIs(t, err, apperrors.ErrExtensionParentMissing)
}

func TestOnRuntimeEnded_ReleasesAnExtensionThatIsGone(
	t *testing.T,
) {
	for _, releaseErr := range []error{nil, errors.New("disk")} {
		var released []domain.Namespace
		graph := &mocks.MockGraph{ReleaseExtensionFn: func(_ context.Context, extension domain.Namespace) error {
			released = append(released, extension)
			return releaseErr
		}}
		runtime := &mocks.MockRuntime{GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		}}

		newUC(&mocks.MockArrow{}, runtime, graph).deps.OnRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
			Ref: themeNs, State: domain.ArrowStateAbsent, LastReturn: &domainRuntime.Return{Method: domain.MethodInstall},
		})

		assert.Equal(t, []domain.Namespace{themeNs}, released)
	}
}

func TestUninstall_AnExtensionAnotherArrowNeeds_GoesOnRunning(
	t *testing.T,
) {
	f := &family{
		placed: []domain.Namespace{themeNs},
		needed: map[domain.Namespace]domain.Namespace{themeNs: otherNs},
		states: map[domain.Namespace]domain.ArrowState{parentNs: domain.ArrowStateReady, themeNs: domain.ArrowStateRunning},
	}

	err := f.harness().Uninstall(context.Background(), parentNs, nil)

	code, _, detail := apperrors.Describe(err)
	assert.Equal(t, "extension_removal_failed", code)
	assert.Equal(t, "other arrows depend on this arrow", detail["message"])
	assert.ErrorContains(t, err, otherNs.String())
	assert.Empty(t, f.stopped)
	assert.Empty(t, f.uninstalled)
}
