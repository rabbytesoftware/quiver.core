package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	arrowrepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
<<<<<<< HEAD
=======
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
>>>>>>> 0bde1c23
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	runtimerepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/parentage"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/rowremoval"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func newArrowUC(
	a arrowrepo.Arrow,
	g *ucmocks.MockGraph,
	rt *ucmocks.MockRuntime,
) ArrowUsecase {
<<<<<<< HEAD
	return NewArrowUsecase(a, g, rt, lifecycle.New(a, rt, g, nil, nil, &ucmocks.MockDownloadQueue{}, "", nil))
=======
	lc, _ := lifecycle.New(a, rt, g, &ucmocks.MockDownloadQueue{}, a, &ucmocks.MockRuntimeNames{}, "")
	return arrowUCWith(a, g, rt, lc)
}

func arrowUCWith(
	a arrowrepo.Arrow,
	g graph.Graph,
	rt runtimerepo.Runtime,
	lc lifecycle.Lifecycle,
) ArrowUsecase {
	return NewArrowUsecase(a, g, rt, lc, rowremoval.New(a, g, rt, lc), parentage.New(g))
>>>>>>> 0bde1c23
}

// --- tests ---

func TestArrowRemove_StateViolationGuard(
	t *testing.T,
) {
	rt := &ucmocks.MockRuntime{GetRuntimeFn: answers(&domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning}, nil)}

	err := newArrowUC(&ucmocks.MockArrow{}, &ucmocks.MockGraph{}, rt).Remove(t.Context(), "test/arrow@v1")

	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestArrowRemove_SuccessWhenAbsent(t *testing.T) {
	removeCalled := false

	rt := &ucmocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
	}
	a := &ucmocks.MockArrow{
		RemoveFn: func(_ context.Context, _ domain.Namespace) error {
			removeCalled = true
			return nil
		},
	}

	uc := newArrowUC(a, &ucmocks.MockGraph{}, rt)
	err := uc.Remove(context.Background(), "test/arrow@v1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !removeCalled {
		t.Fatal("expected arrow.Remove to be called")
	}
}

func TestArrowGetDependents_AnswersWhatARemovalWouldBeRefusedFor(
	t *testing.T,
) {
	broken := errors.New("disk full")
	java, newer := domain.Namespace("github.com/acme/java@v17"), domain.Namespace("github.com/acme/java@v21")
	shop, site := domain.Namespace("github.com/acme/shop@stable"), domain.Namespace("github.com/acme/site@stable")
	naming := func(needers ...domain.Namespace) *ucmocks.MockGraph {
		return &ucmocks.MockGraph{GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return needers, nil
		}}
	}
	keeper := &domainRuntime.ArrowRuntime{
		State:          domain.ArrowStateReady,
		PendingDepSync: &domainRuntime.DepSyncInfo{KeptDeps: []domain.Namespace{java}},
	}
	tests := []struct {
		name       string
		graph      *ucmocks.MockGraph
		runtimes   map[domain.Namespace]*domainRuntime.ArrowRuntime
		catalogErr error
		want       []domain.Namespace
	}{
		{name: "nobody needs it", graph: naming(), want: []domain.Namespace{}},
		{name: "an arrow that names it without a version", graph: naming(site), want: []domain.Namespace{site}},
		{
			name:     "an arrow that keeps it for its files",
			graph:    naming(),
			runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{shop: keeper},
			want:     []domain.Namespace{shop},
		},
		{
			name:     "another version satisfies who names none",
			graph:    naming(site),
			runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{newer: {State: domain.ArrowStateReady}},
			want:     []domain.Namespace{},
		},
		{name: "a name that isn't in the catalog", graph: naming(site), catalogErr: apperrors.ErrNotFound},
		{name: "a catalog that can't be read", graph: naming(site), catalogErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := newArrowUC(javaCatalog(tt.catalogErr, java, newer, shop, site), tt.graph, runtimesOf(tt.runtimes))

			got, err := uc.GetDependents(t.Context(), java.BareNamespace())
			removeErr := uc.Remove(t.Context(), java.BareNamespace())

			require.ErrorIs(t, err, tt.catalogErr)
			assert.ElementsMatch(t, tt.want, got)
			assert.Equal(t, len(tt.want) > 0, errors.Is(removeErr, apperrors.ErrDependentsExist))
		})
	}
}

type versionedArrow struct {
	ucmocks.MockArrow
	versions []domain.Arrow
}

func (v *versionedArrow) ListRepository(
	_ context.Context,
	_ domain.Namespace,
) ([]domain.Arrow, error) {
	return v.versions, nil
}

func javaCatalog(
	err error,
	first domain.Namespace,
	second domain.Namespace,
	others ...domain.Namespace,
) *versionedArrow {
	catalog := &versionedArrow{versions: []domain.Arrow{{Namespace: first}, {Namespace: second}}}
	catalog.ResolveCataloguedFn = func(context.Context, domain.Namespace) (domain.Namespace, error) { return first, err }
	catalog.ListRowsFn = func(context.Context) ([]domain.Namespace, error) {
		return append([]domain.Namespace{first, second}, others...), nil
	}
	return catalog
}

func runtimesOf(
	runtimes map[domain.Namespace]*domainRuntime.ArrowRuntime,
) *ucmocks.MockRuntime {
	return &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return runtimes[ns], nil
		},
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if runtimes[ns] == nil {
				return domain.ArrowStateAbsent, nil
			}
			return runtimes[ns].State, nil
		},
	}
}

func TestArrowGetDependencies_DelegatesToGraph(
	t *testing.T,
) {
	target := domain.Namespace("test/arrow@v1")
	want := models.Plan{{Namespace: "test/dep@v1", Type: domain.ToolDep}}
	called := false

	g := &ucmocks.MockGraph{
		ResolveFn: func(_ context.Context, ns domain.Namespace) (models.Plan, error) {
			called = true
			if ns != target {
				t.Errorf("got ns=%q, want %q", ns, target)
			}
			return want, nil
		},
	}

	uc := newArrowUC(&ucmocks.MockArrow{}, g, &ucmocks.MockRuntime{})
	got, err := uc.GetDependencies(context.Background(), target)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Namespace != want[0].Namespace || got[0].Type != want[0].Type {
		t.Fatalf("got %v, want %v", got, want)
	}
	if !called {
		t.Fatal("expected graph.Resolve to be called")
	}
}

func TestArrowGetDependencies_PropagatesError(
	t *testing.T,
) {
	wantErr := errors.New("cycle detected")
	g := &ucmocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return nil, wantErr
		},
	}

	uc := newArrowUC(&ucmocks.MockArrow{}, g, &ucmocks.MockRuntime{})
	_, err := uc.GetDependencies(context.Background(), "test/arrow@v1")
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

func TestArrowList_DelegatesToArrow(t *testing.T) {
	userInstalled := true
	returnedViews := []models.ArrowView{
		{Namespace: "test/arrow"},
	}

	a := &ucmocks.MockArrow{
		ListFn: func(_ context.Context, ui *bool) ([]models.ArrowView, error) {
			if ui == nil || *ui != userInstalled {
				t.Errorf("unexpected userInstalled param")
			}
			return returnedViews, nil
		},
	}

	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	dtos, err := uc.List(context.Background(), &userInstalled)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(dtos) != 1 {
		t.Fatalf("expected 1 DTO, got %d", len(dtos))
	}
}

func TestArrowGet_DelegatesToArrow(t *testing.T) {
	ns := domain.Namespace("test/arrow@v1")
	returnedArrow := &domain.Arrow{Namespace: ns}

	a := &ucmocks.MockArrow{
		GetFn: func(_ context.Context, got domain.Namespace) (*domain.Arrow, error) {
			if got != ns {
				t.Errorf("got ns=%q, want %q", got, ns)
			}
			return returnedArrow, nil
		},
	}

	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	result, err := uc.Get(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != returnedArrow {
		t.Fatal("expected returned arrow to match")
	}
}

func TestArrowAdd_Success(t *testing.T) {
	called := false
	a := &ucmocks.MockArrow{
		AddFn: func(_ context.Context, _ domain.Namespace) error {
			called = true
			return nil
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	if err := uc.Add(context.Background(), "test/arrow@v1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("expected arrow.Add to be called")
	}
}

func TestArrowAdd_PropagatesError(t *testing.T) {
	expected := errors.New("add error")
	a := &ucmocks.MockArrow{
		AddFn: func(_ context.Context, _ domain.Namespace) error { return expected },
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	if err := uc.Add(context.Background(), "test/arrow@v1"); !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestArrowList_PropagatesError(t *testing.T) {
	expected := errors.New("list error")
	a := &ucmocks.MockArrow{
		ListFn: func(_ context.Context, _ *bool) ([]models.ArrowView, error) {
			return nil, expected
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	if _, err := uc.List(context.Background(), nil); !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

// TestArrowUpdate_ResolveCataloguedError_ReturnsError covers Update's first
// step, distinct from TestArrowUpdate_PropagatesGetError which covers the
// second (u.arrow.Get) — both must independently propagate.
func TestArrowGetDetail_WithRuntime(t *testing.T) {
	ns := domain.Namespace("test/arrow@v1")
	detail := &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: ns}}
	exec := &domainRuntime.Execution{Method: domain.MethodInstall}
	rt := &domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateReady, Execution: exec}

	a := &ucmocks.MockArrow{
		GetDetailFn: func(_ context.Context, _ domain.Namespace) (*models.ArrowDetailView, error) {
			return detail, nil
		},
	}
	mockRT := &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, _ domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return rt, nil
		},
	}

	uc := newArrowUC(a, &ucmocks.MockGraph{}, mockRT)
	dto, err := uc.GetDetail(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dto == nil {
		t.Fatal("expected non-nil DTO")
	}
}

// TestArrowGetDetail_BareNamespace_ResolvesRuntimeAgainstTrackedRef guards a
// real bug: GetDetail used to look up the runtime with the caller's own ns
// verbatim, even when it was a bare namespace (no @ref) that u.arrow.GetDetail
// had already resolved to the tracked ref on view.Metadata.Namespace. The
// runtime repository's aggregates are keyed by the exact ref-qualified
// namespace string, so looking it up under the still-bare ns silently missed
// every genuinely installed arrow queried without an explicit ref -- exactly
// how the CLI and a bare `GET /v0/arrow/:ns` call both reach this path.
func TestArrowGetDetail_BareNamespace_ResolvesRuntimeAgainstTrackedRef(t *testing.T) {
	bareNs := domain.Namespace("test/arrow")
	resolvedNs := domain.Namespace("test/arrow@v1")
	detail := &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: resolvedNs}}
	rt := &domainRuntime.ArrowRuntime{Ref: resolvedNs, State: domain.ArrowStateReady}
	var gotNs domain.Namespace

	a := &ucmocks.MockArrow{
		GetDetailFn: func(_ context.Context, _ domain.Namespace) (*models.ArrowDetailView, error) {
			return detail, nil
		},
	}
	mockRT := &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			gotNs = ns
			return rt, nil
		},
	}

	uc := newArrowUC(a, &ucmocks.MockGraph{}, mockRT)
	dto, err := uc.GetDetail(context.Background(), bareNs)
	require.NoError(t, err)
	require.NotNil(t, dto)
	assert.Equal(t, resolvedNs, gotNs, "runtime must be looked up against the resolved, ref-qualified namespace, not the caller's bare one")
	assert.Equal(t, domain.ArrowStateReady, dto.State)
}

func TestArrowGetDetail_WithoutRuntime(t *testing.T) {
	ns := domain.Namespace("test/arrow@v1")
	detail := &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: ns}}

	a := &ucmocks.MockArrow{
		GetDetailFn: func(_ context.Context, _ domain.Namespace) (*models.ArrowDetailView, error) {
			return detail, nil
		},
	}
	mockRT := &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, _ domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return nil, nil
		},
	}

	uc := newArrowUC(a, &ucmocks.MockGraph{}, mockRT)
	dto, err := uc.GetDetail(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dto == nil {
		t.Fatal("expected non-nil DTO")
	}
}

func TestArrowGetDetail_Methods(
	t *testing.T,
) {
	installed := domain.Arrow{Namespace: "test/arrow@v1"}
	unreadable := errors.New("graph")
	testCases := []struct {
		name    string
		methods []domain.MethodEntry
		err     error
	}{
		{name: "listed", methods: []domain.MethodEntry{{Name: domain.MethodInstall}, {Name: "backup"}}},
		{name: "unreadable", err: unreadable},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var asked domain.Arrow
			lc := lifecycleAnswering(&asked, tc.methods, tc.err)

			detail, err := arrowUCWith(arrowShowing(installed), &ucmocks.MockGraph{}, &ucmocks.MockRuntime{}, lc).GetDetail(t.Context(), "test/arrow")

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, installed, asked)
			assert.Equal(t, tc.methods, methodsOf(detail))
		})
	}
}

func arrowShowing(
	arrow domain.Arrow,
) *ucmocks.MockArrow {
	return &ucmocks.MockArrow{GetDetailFn: func(context.Context, domain.Namespace) (*models.ArrowDetailView, error) {
		return &models.ArrowDetailView{Metadata: arrow}, nil
	}}
}

func lifecycleAnswering(
	asked *domain.Arrow,
	methods []domain.MethodEntry,
	err error,
) *ucmocks.MockLifecycle {
	return &ucmocks.MockLifecycle{MethodsFn: func(_ context.Context, arrow domain.Arrow) ([]domain.MethodEntry, error) {
		*asked = arrow
		return methods, err
	}}
}

func methodsOf(
	detail *models.ArrowDetailDTO,
) []domain.MethodEntry {
	if detail == nil {
		return nil
	}
	return detail.Methods
}

func TestArrowGetDetail_GetDetailError(t *testing.T) {
	expected := errors.New("detail error")
	a := &ucmocks.MockArrow{
		GetDetailFn: func(_ context.Context, _ domain.Namespace) (*models.ArrowDetailView, error) {
			return nil, expected
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	if _, err := uc.GetDetail(context.Background(), "test/arrow@v1"); !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestArrowGetManifest_Success(t *testing.T) {
	ns := domain.Namespace("test/arrow")
	a := &ucmocks.MockArrow{
		ResolveManifestFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	dto, err := uc.GetManifest(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dto == nil {
		t.Fatal("expected non-nil DTO")
	}
}

func TestArrowGetReadme_Success(t *testing.T) {
	ns := domain.Namespace("test/arrow")
	a := &ucmocks.MockArrow{
		ResolveManifestFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns, Readme: "# Docs"}, nil
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	readme, err := uc.GetReadme(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if readme != "# Docs" {
		t.Fatalf("readme = %q, want %q", readme, "# Docs")
	}
}

func TestArrowGetReadme_EmptyReadme_NotFound(t *testing.T) {
	ns := domain.Namespace("test/arrow")
	a := &ucmocks.MockArrow{
		ResolveManifestFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	if _, err := uc.GetReadme(context.Background(), ns); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestArrowGetReadme_ResolveManifestError(t *testing.T) {
	resolveErr := errors.New("resolve error")
	a := &ucmocks.MockArrow{
		ResolveManifestFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return nil, resolveErr
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	if _, err := uc.GetReadme(context.Background(), "test/arrow"); !errors.Is(err, resolveErr) {
		t.Fatalf("expected resolveErr, got %v", err)
	}
}

func TestArrowSeed_AdoptsAPinOfItsOwnRef(t *testing.T) {
	var (
		gotNs       domain.Namespace
		gotKind     domain.SelectorKind
		gotResolved domain.Resolved
		gotManifest []byte
		gotFilename string
	)
	a := &ucmocks.MockArrow{
		AdoptFn: func(
			_ context.Context,
			ns domain.Namespace,
			kind domain.SelectorKind,
			resolved domain.Resolved,
			manifest []byte,
			filename string,
		) error {
			gotNs, gotKind, gotResolved, gotManifest, gotFilename = ns, kind, resolved, manifest, filename
			return nil
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})

	require.NoError(t, uc.Seed(context.Background(), "test/arrow/x@v1", []byte("data")))

	assert.Equal(t, domain.Namespace("test/arrow/x@v1"), gotNs)
	assert.Equal(t, domain.SelectorPin, gotKind)
	assert.Equal(t, domain.Resolved{Ref: "v1"}, gotResolved)
	assert.Equal(t, []byte("data"), gotManifest)
	assert.Equal(t, "ARROW.md", gotFilename)
}

func TestArrowValidateManifest_DelegatesToArrow(t *testing.T) {
	result := &models.ValidationResult{}
	a := &ucmocks.MockArrow{
		ValidateManifestFn: func(_ context.Context, _ []byte) (*models.ValidationResult, error) {
			return result, nil
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	got, err := uc.ValidateManifest(context.Background(), []byte("manifest"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != result {
		t.Fatal("expected returned result to match")
	}
}

func TestArrowListChannels_DelegatesToArrow(t *testing.T) {
	target := domain.Namespace("test/arrow@v1")
	want := []models.ChannelInfo{
		{Name: "stable", Kind: "ordered", Latest: "v1.0.0", Count: 1, Members: []string{"v1.0.0"}},
	}
	called := false

	a := &ucmocks.MockArrow{
		ListChannelsFn: func(_ context.Context, ns domain.Namespace) ([]models.ChannelInfo, error) {
			called = true
			if ns != target {
				t.Errorf("got ns=%q, want %q", ns, target)
			}
			return want, nil
		},
	}

	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	got, err := uc.ListChannels(context.Background(), target)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Name != "stable" {
		t.Fatalf("got %v, want %v", got, want)
	}
	if !called {
		t.Fatal("expected arrow.ListChannels to be called")
	}
}

func TestArrowListChannels_PropagatesError(t *testing.T) {
	wantErr := errors.New("list tags unavailable")
	a := &ucmocks.MockArrow{
		ListChannelsFn: func(_ context.Context, _ domain.Namespace) ([]models.ChannelInfo, error) {
			return nil, wantErr
		},
	}

	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	_, err := uc.ListChannels(context.Background(), "test/arrow@v1")
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

// ─── GetManifest: ResolveManifest error path ─────────────────────────────────

func TestArrowGetManifest_ResolveManifestError(t *testing.T) {
	resolveErr := errors.New("resolve error")
	a := &ucmocks.MockArrow{
		ResolveManifestFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return nil, resolveErr
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})
	if _, err := uc.GetManifest(context.Background(), "test/arrow"); !errors.Is(err, resolveErr) {
		t.Fatalf("expected resolveErr, got %v", err)
	}
}

func TestArrowUsecase_Remove_BareNamespaceResolvesToCataloguedRef(
	t *testing.T,
) {
	var removed domain.Namespace

	arrow := &ucmocks.MockArrow{
		ResolveCataloguedFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
			if ns.BareNamespace() != domain.Namespace("github.com/u/r") {
				t.Errorf("expected a version of github.com/u/r, got %q", ns)
			}
			return domain.Namespace("github.com/u/r@main"), nil
		},
		RemoveFn: func(_ context.Context, ns domain.Namespace) error {
			removed = ns
			return nil
		},
	}
	rt := &ucmocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
	}
	gr := &ucmocks.MockGraph{}

	uc := newArrowUC(arrow, gr, rt)

	if err := uc.Remove(context.Background(), "github.com/u/r"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if removed != domain.Namespace("github.com/u/r@main") {
		t.Errorf("expected removed to be github.com/u/r@main, got %q", removed)
	}
}

func TestArrowGetManifest_ExplicitRef_Resolves(t *testing.T) {
	ns := domain.Namespace("github.com/char2cs/crowbar@v1.2.0")
	a := &ucmocks.MockArrow{
		ResolveManifestFn: func(_ context.Context, resolveNs domain.Namespace) (*domain.Arrow, error) {
			if resolveNs != ns {
				t.Errorf("got ns=%q, want %q", resolveNs, ns)
			}
			return &domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "Crowbar"}}, nil
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})

	got, err := uc.GetManifest(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Name != "Crowbar" {
		t.Fatalf("got name=%q, want %q", got.Name, "Crowbar")
	}
}

func TestArrowGetReadme_ExplicitRef_Resolves(t *testing.T) {
	ns := domain.Namespace("github.com/char2cs/crowbar@v1.2.0")
	a := &ucmocks.MockArrow{
		ResolveManifestFn: func(_ context.Context, resolveNs domain.Namespace) (*domain.Arrow, error) {
			if resolveNs != ns {
				t.Errorf("got ns=%q, want %q", resolveNs, ns)
			}
			return &domain.Arrow{Namespace: ns, Readme: "hello"}, nil
		},
	}
	uc := newArrowUC(a, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{})

	got, err := uc.GetReadme(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "hello" {
		t.Fatalf("got readme=%q, want %q", got, "hello")
	}
}

func TestArrowAdoptInstalled_DelegatesAndLeavesTheRuntimeAlone(t *testing.T) {
	adoptErr := errors.New("adopt error")
	testCases := []struct {
		name    string
		err     error
		wantErr error
	}{
		{name: "adopted"},
		{name: "refused", err: adoptErr, wantErr: adoptErr},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var gotNs domain.Namespace
			var gotRef string
			a := &ucmocks.MockArrow{
				AdoptInstalledFn: func(_ context.Context, ns domain.Namespace, ref string) error {
					gotNs, gotRef = ns, ref
					return tc.err
				},
			}
			rt := &ucmocks.MockRuntime{
				GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
					t.Error("the runtime must not be read")
					return "", nil
				},
			}
			uc := newArrowUC(a, &ucmocks.MockGraph{}, rt)

			err := uc.AdoptInstalled(context.Background(), "github.com/u/r@stable", "v1.2.0")

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
			if gotNs != "github.com/u/r@stable" || gotRef != "v1.2.0" {
				t.Fatalf("expected the identity and ref to reach the catalog, got %q %q", gotNs, gotRef)
			}
		})
	}
}

func TestArrowUsecase_Update_RechecksThroughTheLifecycle(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/app@stable")
	want := models.UpdateResult{Available: &domain.Available{Ref: "stable", Commit: "c2"}}
	lc := &ucmocks.MockLifecycle{
		RecheckFn: func(_ context.Context, got domain.Namespace) (models.UpdateResult, error) {
			assert.Equal(t, ns, got)
			return want, nil
		},
	}

	got, err := arrowUCWith(&ucmocks.MockArrow{}, &ucmocks.MockGraph{}, &ucmocks.MockRuntime{}, lc).Update(context.Background(), ns)

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestArrowRemove_NamesTheDependents(
	t *testing.T,
) {
	dependents := []domain.Namespace{"github.com/acme/site@stable", "github.com/acme/shop@stable"}
	g := &ucmocks.MockGraph{
		GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return dependents, nil
		},
	}

	err := newArrowUC(&ucmocks.MockArrow{}, g, &ucmocks.MockRuntime{}).Remove(t.Context(), "test/arrow@v1")

	require.ErrorIs(t, err, apperrors.ErrDependentsExist)
	var affected *apperrors.AffectedArrowsError
	require.ErrorAs(t, err, &affected)
	assert.Equal(t, map[string]any{
		"namespaces": []string{"github.com/acme/shop@stable", "github.com/acme/site@stable"},
	}, affected.Detail())
}

func TestArrowRemove_KeptForTheFilesOfAnotherArrow_IsRefused(
	t *testing.T,
) {
	java := domain.Namespace("github.com/acme/java@v17")
	shop := domain.Namespace("github.com/acme/shop@stable")
	removed := false
	a := &ucmocks.MockArrow{
		ListRowsFn: func(context.Context) ([]domain.Namespace, error) {
			return []domain.Namespace{java, shop}, nil
		},
		RemoveFn: func(context.Context, domain.Namespace) error {
			removed = true
			return nil
		},
	}
	rt := &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			if ns != shop {
				return nil, nil
			}
			kept := &domainRuntime.DepSyncInfo{KeptDeps: []domain.Namespace{java}}
			return &domainRuntime.ArrowRuntime{State: domain.ArrowStateOutdated, PendingDepSync: kept}, nil
		},
	}

	err := newArrowUC(a, &ucmocks.MockGraph{}, rt).Remove(t.Context(), java)

	require.ErrorIs(t, err, apperrors.ErrDependentsExist)
	var affected *apperrors.AffectedArrowsError
	require.ErrorAs(t, err, &affected)
	assert.Equal(t, map[string]any{"namespaces": []string{shop.String()}}, affected.Detail())
	assert.False(t, removed)
}

func TestArrowRemove_DependentsUnreadable(
	t *testing.T,
) {
	broken := errors.New("store error")
	g := &ucmocks.MockGraph{
		GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return nil, broken
		},
	}

	err := newArrowUC(&ucmocks.MockArrow{}, g, &ucmocks.MockRuntime{}).Remove(t.Context(), "test/arrow@v1")

	assert.ErrorIs(t, err, broken)
	assert.NotErrorIs(t, err, apperrors.ErrDependentsExist)
}

type removalCase struct {
	name        string
	cancelled   error
	wantRemoved bool
}

func TestArrowRemove_CancelsAWaitingDownloadFirst(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/app@v1")
	testCases := []removalCase{
		{"cancelled", nil, true},
		{"the queue cannot be written", assert.AnError, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkRemoval(t, tc, ns) })
	}
}

func checkRemoval(
	t *testing.T,
	tc removalCase,
	ns domain.Namespace,
) {
	removed := false
	a := &ucmocks.MockArrow{RemoveFn: func(context.Context, domain.Namespace) error {
		removed = true
		return nil
	}}
	queue := &ucmocks.MockDownloadQueue{
		Current: downloadjob.Queue{Jobs: []downloadjob.Job{{ID: "a", Namespace: ns, Stage: downloadjob.StageDownloading}}},
		Err:     tc.cancelled,
	}
	g, rt := &ucmocks.MockGraph{}, &ucmocks.MockRuntime{}

<<<<<<< HEAD
	err := NewArrowUsecase(a, g, rt, lifecycle.New(a, rt, g, nil, nil, queue, "", nil)).Remove(t.Context(), ns)
=======
	lc, _ := lifecycle.New(a, rt, g, queue, a, &ucmocks.MockRuntimeNames{}, "")
	err := arrowUCWith(a, g, rt, lc).Remove(t.Context(), ns)
>>>>>>> 0bde1c23

	require.ErrorIs(t, err, tc.cancelled)
	assert.Equal(t, []string{"cancel a"}, queue.Calls)
	assert.Equal(t, tc.wantRemoved, removed)
}

func TestArrowRemove_MethodRunsBeside_IsRefused(
	t *testing.T,
) {
	tests := map[string]struct {
		row  *domainRuntime.ArrowRuntime
		fail error
		want error
	}{
		"a method still runs": {
			row:  &domainRuntime.ArrowRuntime{SideRun: &domainRuntime.Execution{Method: "backup"}},
			want: apperrors.ErrMethodRunning,
		},
		"the runtime can't be read": {fail: errBeside, want: errBeside},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			rt := &ucmocks.MockRuntime{GetRuntimeFn: answers(tc.row, tc.fail)}

			err := newArrowUC(&ucmocks.MockArrow{}, &ucmocks.MockGraph{}, rt).Remove(t.Context(), "test/arrow@v1")

			require.ErrorIs(t, err, tc.want)
		})
	}
}

func answers(
	row *domainRuntime.ArrowRuntime,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return row, err
	}
}

var errBeside = errors.New("read failed")

type measuredArrow struct {
	ucmocks.MockArrow
}

func (m *measuredArrow) MeasureUsage(
	_ context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	if ns != "github.com/user/repo@stable" {
		return diskusage.Usage{}, apperrors.ErrStateViolation
	}
	return diskusage.Usage{Bytes: 10, Files: 1}, nil
}

func TestArrowUsecase_MeasureUsage(
	t *testing.T,
) {
	uc := NewArrowUsecase(&measuredArrow{}, nil, nil, nil, nil, nil)

	got, err := uc.MeasureUsage(context.Background(), "github.com/user/repo@stable")
	_, refused := uc.MeasureUsage(context.Background(), "github.com/user/other@stable")

	require.NoError(t, err)
	assert.Equal(t, diskusage.Usage{Bytes: 10, Files: 1}, got)
	assert.ErrorIs(t, refused, apperrors.ErrStateViolation)
}

const (
	serverRow = domain.Namespace("github.com/acme/server@stable")
	mapsRow   = domain.Namespace("github.com/acme/maps@stable")
)

func TestArrow_ListAndDetailNameTheParentOfAnExtension(
	t *testing.T,
) {
	for _, unreadable := range []error{nil, assert.AnError} {
		a := &ucmocks.MockArrow{
			ListFn: func(context.Context, *bool) ([]models.ArrowView, error) {
				return []models.ArrowView{{Namespace: mapsRow.BareNamespace(), Versions: []models.VersionView{{Namespace: mapsRow}}}}, nil
			},
			GetDetailFn: func(context.Context, domain.Namespace) (*models.ArrowDetailView, error) {
				return &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: mapsRow}, State: domain.ArrowStateReady}, nil
			},
		}
		rt := &ucmocks.MockRuntime{GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateReady, nil
		}}
		g := &ucmocks.MockGraph{}
		g.ParentOfFn = func(context.Context, domain.Namespace) (domain.Namespace, bool, error) {
			return serverRow, true, unreadable
		}

		arrows, listErr := newArrowUC(a, g, rt).List(t.Context(), nil)
		detail, detailErr := newArrowUC(a, g, rt).GetDetail(t.Context(), mapsRow)

		require.ErrorIs(t, listErr, unreadable)
		require.ErrorIs(t, detailErr, unreadable)
		if unreadable != nil {
			continue
		}
		require.Len(t, arrows, 1)
		assert.Equal(t, serverRow, arrows[0].Parent)
		assert.Equal(t, serverRow, detail.Parent)
	}
}

func TestArrowRemove_WhatIsStillToBeWritten_IsSettledFirst(
	t *testing.T,
) {
	tests := map[string]struct {
		unsettled error
		readErr   error
		want      error
	}{
		"it can be written now":                {nil, nil, nil},
		"it still can't be":                    {assert.AnError, nil, assert.AnError},
		"it can't be and nobody reads the row": {assert.AnError, apperrors.ErrStateUnreadable, nil},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			err := newArrowUC(&ucmocks.MockArrow{}, &ucmocks.MockGraph{}, installingUntilSettled(tc.unsettled, tc.readErr)).Remove(t.Context(), "test/arrow@v1")

			require.ErrorIs(t, err, tc.want)
		})
	}
}

func installingUntilSettled(
	unsettled error,
	readErr error,
) *ucmocks.MockRuntime {
	rt, state := &ucmocks.MockRuntime{}, domain.ArrowStateInstalling
	rt.SettleFn = func(context.Context, domain.Namespace) error {
		state = map[bool]domain.ArrowState{true: domain.ArrowStateAbsent, false: state}[unsettled == nil]
		return unsettled
	}
	rt.GetStateFn = func(context.Context, domain.Namespace) (domain.ArrowState, error) { return state, readErr }
	rt.GetRuntimeFn = func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{State: state}, readErr
	}
	return rt
}
