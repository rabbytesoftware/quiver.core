package usecases

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

// newUC wires the usecase to a real lifecycle over the same mocks, so a test
// observes what reaches the repositories.
func newUC(a *ucmocks.MockArrow, rt *ucmocks.MockRuntime, g *ucmocks.MockGraph) RuntimeUsecase {
	return NewRuntimeUsecase(a, rt, lifecycle.New(a, rt, g))
}

func TestRuntimeNewUsecase_DoesNotPanic(t *testing.T) {
	uc := newUC(&ucmocks.MockArrow{}, &ucmocks.MockRuntime{}, &ucmocks.MockGraph{})
	if uc == nil {
		t.Fatal("expected non-nil usecase")
	}
}

func TestRuntimeRuntimeExists_DelegatesToRuntime(t *testing.T) {
	rt := &ucmocks.MockRuntime{
		RuntimeExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) {
			return true, nil
		},
	}
	uc := newUC(&ucmocks.MockArrow{}, rt, &ucmocks.MockGraph{})
	exists, err := uc.RuntimeExists(context.Background(), "test/arrow@v1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !exists {
		t.Fatal("expected true")
	}
}

func TestRuntimeStart_DelegatesToRuntime(t *testing.T) {
	called := false
	rt := &ucmocks.MockRuntime{
		StartFn: func(_ context.Context) { called = true },
	}
	newUC(&ucmocks.MockArrow{}, rt, &ucmocks.MockGraph{}).Start(context.Background())
	if !called {
		t.Fatal("expected runtime.Start to be called")
	}
}

// Every built-in is a fact about the execution, so a request that sets one is
// asking for something Quiver cannot honour and must be told so.
func TestRuntimeUsecase_ReservedVariable_RejectedOnEveryEntryPoint(t *testing.T) {
	entryPoints := map[string]func(uc RuntimeUsecase, vars map[string]string) error{
		"install": func(uc RuntimeUsecase, vars map[string]string) error {
			_, err := uc.Install(context.Background(), "github.com/user/repo@v1", vars)
			return err
		},
		"uninstall": func(uc RuntimeUsecase, vars map[string]string) error {
			return uc.Uninstall(context.Background(), "github.com/user/repo@v1", vars)
		},
		"execute": func(uc RuntimeUsecase, vars map[string]string) error {
			return uc.Execute(context.Background(), "github.com/user/repo@v1", domain.MethodExecute, vars)
		},
		"update": func(uc RuntimeUsecase, vars map[string]string) error {
			_, err := uc.Update(context.Background(), "github.com/user/repo@v1", vars)
			return err
		},
	}

	for entry, call := range entryPoints {
		for _, name := range domain.ReservedVariableNames() {
			t.Run(entry+"/"+name, func(t *testing.T) {
				reached := false
				rt := &ucmocks.MockRuntime{
					BeginInstallFn: func(_ context.Context, _ domain.Namespace, _ map[string]string) error {
						reached = true
						return nil
					},
					BeginUninstallFn: func(_ context.Context, _ domain.Namespace, _ map[string]string) error {
						reached = true
						return nil
					},
					BeginExecutionFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) error {
						reached = true
						return nil
					},
					BeginUpdateFn: func(context.Context, domain.Namespace, map[string]string, string) error {
						reached = true
						return nil
					},
				}
				uc := newUC(&ucmocks.MockArrow{}, rt, &ucmocks.MockGraph{})

				err := call(uc, map[string]string{name: "hijacked"})

				if !errors.Is(err, apperrors.ErrReservedVariable) {
					t.Fatalf("expected ErrReservedVariable, got %v", err)
				}
				if reached {
					t.Fatal("request reached the runtime repository instead of being rejected")
				}
			})
		}
	}
}

func TestRuntimeUsecase_SeveralReservedVariables_RejectsDeterministically(t *testing.T) {
	uc := newUC(&ucmocks.MockArrow{}, &ucmocks.MockRuntime{}, &ucmocks.MockGraph{})

	vars := map[string]string{}
	for _, name := range domain.ReservedVariableNames() {
		vars[name] = "hijacked"
	}

	_, first := uc.Install(context.Background(), "github.com/user/repo@v1", vars)
	require.ErrorIs(t, first, apperrors.ErrReservedVariable)
	for range 20 {
		_, err := uc.Install(context.Background(), "github.com/user/repo@v1", vars)
		assert.Equal(t, first, err)
	}
}

func TestRuntimeUsecase_NonReservedVariable_ReachesTheRepository(t *testing.T) {
	var gotInstall, gotUninstall, gotExecute map[string]string
	rt := &ucmocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
		BeginInstallFn: func(_ context.Context, _ domain.Namespace, vars map[string]string) error {
			gotInstall = vars
			return nil
		},
		BeginUninstallFn: func(_ context.Context, _ domain.Namespace, vars map[string]string) error {
			gotUninstall = vars
			return nil
		},
		BeginExecutionFn: func(_ context.Context, _ domain.Namespace, _ string, vars map[string]string) error {
			gotExecute = vars
			return nil
		},
	}
	a := &ucmocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
		GetFn:    func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) { return &domain.Arrow{}, nil },
	}
	g := &ucmocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (graph.Plan, error) {
			return nil, nil
		},
		HasDependentsFn: func(_ context.Context, _, _ domain.Namespace) (bool, error) { return false, nil },
	}
	uc := newUC(a, rt, g)

	vars := map[string]string{"PORT": "8080"}
	ns := domain.Namespace("github.com/user/repo@v1")

	if _, err := uc.Install(context.Background(), ns, vars); err != nil {
		t.Fatalf("install: %v", err)
	}
	if err := uc.Uninstall(context.Background(), ns, vars); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if err := uc.Execute(context.Background(), ns, domain.MethodExecute, vars); err != nil {
		t.Fatalf("execute: %v", err)
	}

	for name, got := range map[string]map[string]string{
		"install":   gotInstall,
		"uninstall": gotUninstall,
		"execute":   gotExecute,
	} {
		if got["PORT"] != "8080" {
			t.Fatalf("%s: expected PORT=8080 to reach the repository, got %v", name, got)
		}
	}
}

func TestRuntimeUsecase_NoVariables_IsNotRejected(t *testing.T) {
	uc := newUC(&ucmocks.MockArrow{}, &ucmocks.MockRuntime{}, &ucmocks.MockGraph{
		HasDependentsFn: func(_ context.Context, _, _ domain.Namespace) (bool, error) { return false, nil },
	})

	if err := uc.Uninstall(context.Background(), "github.com/user/repo@v1", nil); err != nil {
		t.Fatalf("expected nil vars to pass, got %v", err)
	}
}

// A catalog view is keyed by the bare arrow identity; the installed refs live
// in Versions, and a runtime aggregate exists per ref. Looking the runtime up
// by the bare namespace never matches, so every arrow reports the synthesized
// "absent" and `quiver ps` can never show anything running.
func TestRuntimeListRuntimes_ReadsRuntimePerVersionNotBareNamespace(t *testing.T) {
	bare := domain.Namespace("github.com/user/app")
	versioned := domain.Namespace("github.com/user/app@v1")

	a := &ucmocks.MockArrow{
		ListFn: func(_ context.Context, _ *bool) ([]models.ArrowView, error) {
			return []models.ArrowView{{
				Namespace: bare,
				Versions:  []models.VersionView{{Namespace: versioned}},
			}}, nil
		},
	}
	rt := &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			if ns != versioned {
				return nil, nil
			}
			return &domainRuntime.ArrowRuntime{Ref: versioned, State: domain.ArrowStateRunning}, nil
		},
	}
	uc := newUC(a, rt, &ucmocks.MockGraph{})

	got, err := uc.ListRuntimes(context.Background())

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, versioned, got[0].Ref, "the runtime is keyed by the versioned namespace")
	assert.Equal(t, domain.ArrowStateRunning, got[0].State,
		"a running arrow must not be reported as absent")
}

// An arrow in the catalog that was never installed has no runtime aggregate.
// Reporting it as absent is right; dropping it from the listing is not.
func TestRuntimeListRuntimes_SynthesizesAbsentForUninstalledVersion(t *testing.T) {
	versioned := domain.Namespace("github.com/user/app@v1")

	a := &ucmocks.MockArrow{
		ListFn: func(_ context.Context, _ *bool) ([]models.ArrowView, error) {
			return []models.ArrowView{{
				Namespace: "github.com/user/app",
				Versions:  []models.VersionView{{Namespace: versioned}},
			}}, nil
		},
	}
	rt := &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, _ domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return nil, nil
		},
	}
	uc := newUC(a, rt, &ucmocks.MockGraph{})

	got, err := uc.ListRuntimes(context.Background())

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, versioned, got[0].Ref)
	assert.Equal(t, domain.ArrowStateAbsent, got[0].State)
}

// Every installed ref is its own runtime, so an arrow with two of them
// contributes two rows rather than one.
func TestRuntimeListRuntimes_ReportsEveryVersion(t *testing.T) {
	a := &ucmocks.MockArrow{
		ListFn: func(_ context.Context, _ *bool) ([]models.ArrowView, error) {
			return []models.ArrowView{{
				Namespace: "github.com/user/app",
				Versions: []models.VersionView{
					{Namespace: "github.com/user/app@v1"},
					{Namespace: "github.com/user/app@v2"},
				},
			}}, nil
		},
	}
	rt := &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateReady}, nil
		},
	}
	uc := newUC(a, rt, &ucmocks.MockGraph{})

	got, err := uc.ListRuntimes(context.Background())

	require.NoError(t, err)
	require.Len(t, got, 2)
}

// ps is what a user runs when something is already wrong, so one unreadable
// aggregate must not take the whole listing down with it.
func TestRuntimeListRuntimes_OneUnreadableAggregateDoesNotFailTheList(t *testing.T) {
	broken := domain.Namespace("github.com/user/broken@v1")
	fine := domain.Namespace("github.com/user/fine@v1")

	a := &ucmocks.MockArrow{
		ListFn: func(_ context.Context, _ *bool) ([]models.ArrowView, error) {
			return []models.ArrowView{
				{Namespace: "github.com/user/broken", Versions: []models.VersionView{{Namespace: broken}}},
				{Namespace: "github.com/user/fine", Versions: []models.VersionView{{Namespace: fine}}},
			}, nil
		},
	}
	rt := &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			if ns == broken {
				return nil, assert.AnError
			}
			return &domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateRunning}, nil
		},
	}
	uc := newUC(a, rt, &ucmocks.MockGraph{})

	got, err := uc.ListRuntimes(context.Background())

	require.NoError(t, err, "a single bad aggregate must not fail the listing")
	require.Len(t, got, 2)
	assert.Equal(t, domain.ArrowStateAbsent, got[0].State, "the unreadable one reports absent")
	assert.Equal(t, domain.ArrowStateRunning, got[1].State, "the readable one is unaffected")
}

func TestRuntimeGetRuntime_ResolvesBareNamespace(t *testing.T) {
	bare := domain.Namespace("github.com/user/app")
	versioned := domain.Namespace("github.com/user/app@main")

	a := &ucmocks.MockArrow{
		ResolveCataloguedFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
			if ns == bare {
				return versioned, nil
			}
			return ns, nil
		},
		ExistsFn: func(_ context.Context, ns domain.Namespace) (bool, error) {
			return ns == versioned, nil
		},
	}
	rt := &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			if ns != versioned {
				return nil, nil
			}
			return &domainRuntime.ArrowRuntime{Ref: versioned, State: domain.ArrowStateReady}, nil
		},
	}
	uc := newUC(a, rt, &ucmocks.MockGraph{})

	got, err := uc.GetRuntime(context.Background(), bare)

	require.NoError(t, err)
	assert.Equal(t, versioned, got.Ref)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestRuntimeUsecase_ThinVerbs_ReachTheLifecycle(t *testing.T) {
	ns := domain.Namespace("github.com/user/app@stable")
	var calls []string
	lc := &ucmocks.MockLifecycle{
		UpdateFn: func(context.Context, domain.Namespace, map[string]string) (bool, error) {
			calls = append(calls, "update")
			return true, nil
		},
		StopFn: func(context.Context, domain.Namespace) error {
			calls = append(calls, "stop")
			return nil
		},
		ResetFn: func(context.Context, domain.Namespace) error {
			calls = append(calls, "reset")
			return nil
		},
		SettlingFn: func(domain.Namespace) bool {
			calls = append(calls, "settling")
			return true
		},
		DrainFn: func(context.Context) error {
			calls = append(calls, "drain")
			return assert.AnError
		},
	}
	uc := NewRuntimeUsecase(&ucmocks.MockArrow{}, &ucmocks.MockRuntime{}, lc)
	ctx := context.Background()

	started, err := uc.Update(ctx, ns, nil)
	require.NoError(t, err)
	assert.True(t, started)
	require.NoError(t, uc.Stop(ctx, ns))
	require.NoError(t, uc.Reset(ctx, ns))
	assert.True(t, uc.Settling(ns))
	require.ErrorIs(t, uc.Drain(ctx), assert.AnError)

	assert.Equal(t, []string{"update", "stop", "reset", "settling", "drain"}, calls)
}

func TestRuntimeGetRuntime_Failures(t *testing.T) {
	ns := domain.Namespace("github.com/user/app@stable")

	testCases := []struct {
		name       string
		resolveErr error
		runtimeErr error
		exists     bool
		existsErr  error
		wantErr    error
		wantState  domain.ArrowState
	}{
		{name: "not catalogued", resolveErr: apperrors.ErrNotFound, wantErr: apperrors.ErrNotFound},
		{name: "runtime unreadable", runtimeErr: assert.AnError, wantErr: assert.AnError},
		{name: "catalog unreadable", existsErr: assert.AnError, wantErr: assert.AnError},
		{name: "no such arrow", wantErr: apperrors.ErrNotFound},
		{name: "catalogued but never installed", exists: true, wantState: domain.ArrowStateAbsent},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a := &ucmocks.MockArrow{
				ResolveCataloguedFn: func(_ context.Context, got domain.Namespace) (domain.Namespace, error) {
					return got, tc.resolveErr
				},
				ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return tc.exists, tc.existsErr },
			}
			rt := &ucmocks.MockRuntime{
				GetRuntimeFn: func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
					return nil, tc.runtimeErr
				},
			}

			got, err := newUC(a, rt, &ucmocks.MockGraph{}).GetRuntime(context.Background(), ns)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantState, got.State)
		})
	}
}

func TestRuntimeUsecase_ReadOutput_OfTheCataloguedRow(
	t *testing.T,
) {
	unknown := errors.New("no such arrow")
	printed := domainRuntime.Output{Text: "hi\n", Next: 3}
	arrows := &ucmocks.MockArrow{ResolveCataloguedFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
		if ns != "github.com/u/r" {
			return "", unknown
		}
		return ns.WithRef("stable"), nil
	}}
	var asked domain.Namespace
	runtimes := &ucmocks.MockRuntime{ReadOutputFn: func(_ context.Context, ns domain.Namespace, _ string, _ int64, _ bool) (domainRuntime.Output, error) {
		asked = ns
		return printed, nil
	}}
	uc := NewRuntimeUsecase(arrows, runtimes, nil)

	got, err := uc.ReadOutput(t.Context(), "github.com/u/r", domain.MethodExecute, 0, false)
	_, refused := uc.ReadOutput(t.Context(), "github.com/u/other", domain.MethodExecute, 0, false)

	require.NoError(t, err)
	assert.Equal(t, printed, got)
	assert.Equal(t, domain.Namespace("github.com/u/r@stable"), asked)
	assert.ErrorIs(t, refused, unknown)
}

const (
	heldRow    = domain.Namespace("github.com/user/app@stable")
	dependency = domain.Namespace("github.com/user/dep@v1")
)

type heldInstall struct {
	states  map[domain.Namespace]domain.ArrowState
	ended   chan domainRuntime.ArrowRuntime
	begun   []string
	pending *domainRuntime.DepSyncInfo
}

func newHeldInstall() *heldInstall {
	return &heldInstall{
		states: map[domain.Namespace]domain.ArrowState{},
		ended:  make(chan domainRuntime.ArrowRuntime, 1),
	}
}

func (h *heldInstall) end() {
	h.states[dependency] = domain.ArrowStateReady
	h.ended <- domainRuntime.ArrowRuntime{
		Ref:        dependency,
		LastReturn: &domainRuntime.Return{Method: domain.MethodInstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	}
}

func (h *heldInstall) usecase() RuntimeUsecase {
	current := &domain.Arrow{Namespace: heldRow}
	target := &domain.Arrow{Namespace: heldRow}
	arrow := &ucmocks.MockArrow{
		ExistsFn: func(
			_ context.Context,
			_ domain.Namespace,
		) (bool, error) {
			return true, nil
		},
		GetFn: func(
			_ context.Context,
			_ domain.Namespace,
		) (*domain.Arrow, error) {
			return current, nil
		},
		CheckAvailableFn: func(
			_ context.Context,
			_ domain.Namespace,
		) (*domain.Available, error) {
			return &domain.Available{Ref: "v2", Commit: "c2"}, nil
		},
		RefreshToTargetFn: func(
			_ context.Context,
			_ domain.Namespace,
			_ domain.Available,
		) (*domain.Arrow, error) {
			return target, nil
		},
	}
	runtime := &ucmocks.MockRuntime{
		GetStateFn: func(
			_ context.Context,
			ns domain.Namespace,
		) (domain.ArrowState, error) {
			return h.states[ns], nil
		},
		GetRuntimeFn: func(
			_ context.Context,
			_ domain.Namespace,
		) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{Ref: heldRow, State: h.states[heldRow], PendingDepSync: h.pending}, nil
		},
		MarkOutdatedFn: func(
			_ context.Context,
			ns domain.Namespace,
			added []domain.Namespace,
			_ []domain.Namespace,
		) error {
			h.states[ns] = domain.ArrowStateOutdated
			h.pending = &domainRuntime.DepSyncInfo{AddedDeps: added}
			return nil
		},
		ListenEndedFn: func(
			_ context.Context,
			_ domain.Namespace,
		) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return h.ended, func() {}, nil
		},
		BeginInstallFn: func(
			_ context.Context,
			ns domain.Namespace,
			_ map[string]string,
		) error {
			h.begun = append(h.begun, "install "+ns.String())
			return nil
		},
		BeginUpdateFn: func(
			_ context.Context,
			ns domain.Namespace,
			_ map[string]string,
			_ string,
		) error {
			h.begun = append(h.begun, "update "+ns.String())
			return nil
		},
	}
	graph := &ucmocks.MockGraph{
		ResolveFn: func(
			_ context.Context,
			_ domain.Namespace,
		) (models.Plan, error) {
			return models.Plan{{Namespace: dependency, Type: domain.ToolDep}}, nil
		},
		DiffDepsFn: func(
			_ *domain.Arrow,
			_ *domain.Arrow,
		) models.DepDiff {
			return models.DepDiff{Added: []domain.DependencyEdge{{Namespace: dependency}}}
		},
	}
	return newUC(arrow, runtime, graph)
}

type verb struct {
	name  string
	state domain.ArrowState
	run   func(
		ctx context.Context,
		uc RuntimeUsecase,
	) (bool, error)
	wantBegun []string
}

func verbsWithDependencies() []verb {
	return []verb{
		{
			name:  "install",
			state: domain.ArrowStateAbsent,
			run: func(
				ctx context.Context,
				uc RuntimeUsecase,
			) (bool, error) {
				return uc.Install(ctx, heldRow, nil)
			},
			wantBegun: []string{"install " + dependency.String(), "install " + heldRow.String()},
		},
		{
			name:  "update",
			state: domain.ArrowStateReady,
			run: func(
				ctx context.Context,
				uc RuntimeUsecase,
			) (bool, error) {
				return uc.Update(ctx, heldRow, nil)
			},
			wantBegun: []string{"install " + dependency.String(), "update " + heldRow.String()},
		},
	}
}

func TestRuntime_TheClientLeavesWhileADependencyInstalls_TheArrowFollows(
	t *testing.T,
) {
	for _, tc := range verbsWithDependencies() {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				held := newHeldInstall()
				held.states[heldRow] = tc.state
				uc := held.usecase()
				client, leave := context.WithCancel(context.Background())
				answered := make(chan error, 1)
				go func() {
					_, err := tc.run(client, uc)
					answered <- err
				}()
				synctest.Wait()

				leave()
				synctest.Wait()
				held.end()

				require.NoError(t, <-answered)
				assert.Equal(t, tc.wantBegun, held.begun)
			})
		})
	}
}

func TestRuntime_CoreEndsWhileADependencyInstalls_TheVerbEnds(
	t *testing.T,
) {
	for _, tc := range verbsWithDependencies() {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				held := newHeldInstall()
				held.states[heldRow] = tc.state
				uc := held.usecase()
				running, stop := context.WithCancel(context.Background())
				defer stop()
				uc.Start(running)
				answered := make(chan error, 1)
				go func() {
					_, err := tc.run(context.Background(), uc)
					answered <- err
				}()
				synctest.Wait()

				stop()

				require.ErrorIs(t, <-answered, context.Canceled)
				assert.Equal(t, tc.wantBegun[:1], held.begun)
			})
		})
	}
}

func TestRuntime_Download_GoesToTheCataloguedRow(
	t *testing.T,
) {
	const asked, row = domain.Namespace("github.com/u/r"), domain.Namespace("github.com/u/r@stable")
	unknown := errors.New("no such row")
	for name, resolveErr := range map[string]error{"catalogued": nil, "unknown": unknown} {
		t.Run(name, func(
			t *testing.T,
		) {
			var reached []domain.Namespace
			arrows := &ucmocks.MockArrow{ResolveCataloguedFn: func(context.Context, domain.Namespace) (domain.Namespace, error) {
				return row, resolveErr
			}}
			runtimes := &ucmocks.MockRuntime{
				ChangeDownloadFn: func(ns domain.Namespace, _ domainRuntime.DownloadChange) error {
					reached = append(reached, ns)
					return nil
				},
				CancelDownloadFn: func(ns domain.Namespace) error {
					reached = append(reached, ns)
					return nil
				},
			}
			uc := newUC(arrows, runtimes, &ucmocks.MockGraph{})

			changed := uc.ChangeDownload(context.Background(), asked, domainRuntime.DownloadChange{})
			cancelled := uc.CancelDownload(context.Background(), asked)

			require.ErrorIs(t, changed, resolveErr)
			require.ErrorIs(t, cancelled, resolveErr)
			assert.Equal(t, resolveErr == nil, len(reached) == 2)
			for _, ns := range reached {
				assert.Equal(t, row, ns)
			}
		})
	}
}

type heldUninstall struct {
	lifecycle.Lifecycle
	extensionsGone chan struct{}
}

func (h *heldUninstall) Uninstall(
	ctx context.Context,
	_ domain.Namespace,
	_ map[string]string,
) error {
	select {
	case <-h.extensionsGone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestRuntime_Uninstall_WhileItsExtensionsGo_EndsOnlyWithCore(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		coreEnds   bool
		clientGoes bool
		want       error
	}{
		{name: "the client leaves", clientGoes: true},
		{name: "core ends", coreEnds: true, want: context.Canceled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				held := &heldUninstall{extensionsGone: make(chan struct{})}
				uc := NewRuntimeUsecase(&ucmocks.MockArrow{}, &ucmocks.MockRuntime{}, held)
				running, stop := context.WithCancel(context.Background())
				defer stop()
				uc.Start(running)
				client, leave := context.WithCancel(context.Background())
				defer leave()
				answered := make(chan error, 1)
				go func() { answered <- uc.Uninstall(client, heldRow, nil) }()
				synctest.Wait()

				if tc.clientGoes {
					leave()
				}
				if tc.coreEnds {
					stop()
				}
				synctest.Wait()
				close(held.extensionsGone)

				require.ErrorIs(t, <-answered, tc.want)
			})
		})
	}
}
