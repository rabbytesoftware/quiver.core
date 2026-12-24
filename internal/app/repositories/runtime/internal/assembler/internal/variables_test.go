package assemblerinternal_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func newTestAsynxRuntimeForVars(t *testing.T) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	return ax
}

func testNsForVars() domain.Namespace {
	return domain.Namespace("github.com/user/repo@v1.0.0")
}

func testGetArrow(arrow *domain.Arrow) assemblerinternal.GetArrowFn {
	return func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		if arrow == nil {
			return nil, asynxModels.ErrNotFound
		}
		return arrow, nil
	}
}

func TestVariables_Resolve_BuiltIns(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{Namespace: ns}
	os := domain.OSDarwinARM64
	vault := &mocks.Vault{WorkDirValue: "/tmp/workdir"}
	axRuntime := newTestAsynxRuntimeForVars(t)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, vault, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	assert.Equal(t, "/tmp/workdir", vars["INSTALL_PATH"])
	assert.Equal(t, "/tmp/workdir", vars["WORKDIR"])
	assert.Equal(t, ns.String(), vars["ARROW_NAMESPACE"])
	assert.Equal(t, os.String(), vars["PLATFORM"])
	assert.Equal(t, "v1.0.0", vars["REF"])
}

func TestVariables_Resolve_Ref(
	t *testing.T,
) {
	testCases := []struct {
		name        string
		ns          domain.Namespace
		expectedRef string
	}{
		{
			name:        "tag ref",
			ns:          domain.Namespace("github.com/user/repo@v1.2.0"),
			expectedRef: "v1.2.0",
		},
		{
			name:        "branch ref",
			ns:          domain.Namespace("github.com/user/repo@main"),
			expectedRef: "main",
		},
		{
			name:        "refless namespace yields empty ref",
			ns:          domain.Namespace("github.com/user/repo"),
			expectedRef: "",
		},
		{
			name:        "quiver-hosted namespace with ref",
			ns:          domain.Namespace("github.com/user/repo/auid@v3"),
			expectedRef: "v3",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow := &domain.Arrow{Namespace: tc.ns}
			axRuntime := newTestAsynxRuntimeForVars(t)

			vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, domain.OSDarwinARM64).Resolve(
				context.Background(), tc.ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
			)
			require.NoError(t, err)
			assert.Equal(t, tc.expectedRef, vars["REF"])
		})
	}
}

func TestVariables_Resolve_NilVault_NoInstallPath(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{Namespace: ns}
	os := domain.OSDarwinARM64
	axRuntime := newTestAsynxRuntimeForVars(t)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	_, hasInstallPath := vars["INSTALL_PATH"]
	assert.False(t, hasInstallPath)
	assert.Equal(t, ns.String(), vars["ARROW_NAMESPACE"])
}

func TestVariables_Resolve_WithDefaults(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{
			{Name: "DB_HOST", Default: "localhost"},
			{Name: "DB_PORT", Default: "5432"},
		},
	}
	os := domain.OSDarwinARM64
	axRuntime := newTestAsynxRuntimeForVars(t)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	assert.Equal(t, "localhost", vars["DB_HOST"])
	assert.Equal(t, "5432", vars["DB_PORT"])
}

func TestVariables_Resolve_UserVarsOverrideDefaults(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{
			{Name: "DB_HOST", Default: "localhost"},
		},
	}
	os := domain.OSDarwinARM64
	axRuntime := newTestAsynxRuntimeForVars(t)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), map[string]string{"DB_HOST": "production.db"},
	)
	require.NoError(t, err)
	assert.Equal(t, "production.db", vars["DB_HOST"])
}

func TestVariables_Resolve_MissingRequired_Error(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{
			{Name: "REQUIRED_VAR", Default: ""},
		},
	}
	os := domain.OSDarwinARM64
	axRuntime := newTestAsynxRuntimeForVars(t)

	_, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute,
		stepsUnderTest(arrow), nil,
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMissingVariable)
}

func TestVariables_Resolve_MissingRequired_ProvidedByUser(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{
			{Name: "REQUIRED_VAR", Default: ""},
		},
	}
	os := domain.OSDarwinARM64
	axRuntime := newTestAsynxRuntimeForVars(t)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), map[string]string{"REQUIRED_VAR": "value"},
	)
	require.NoError(t, err)
	assert.Equal(t, "value", vars["REQUIRED_VAR"])
}

func TestVariables_Resolve_StoredVarsFromLastReturn(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{Namespace: ns}
	os := domain.OSDarwinARM64
	axRuntime := newTestAsynxRuntimeForVars(t)

	cmdImpl := &setStoredVarsCommand{ns: ns, storedVars: map[string]string{"STORED_VAR": "stored_value"}}
	_, err := axRuntime.Send(context.Background(), cmdImpl)
	require.NoError(t, err)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	assert.Equal(t, "stored_value", vars["STORED_VAR"])
}

func TestVariables_Resolve_DepBuiltIns_WithVault(
	t *testing.T,
) {
	ns := testNsForVars()
	depNs := domain.Namespace("github.com/user/dep")
	os := domain.OSDarwinARM64

	depArrow := &domain.Arrow{
		Namespace: depNs,
		Targets:   map[domain.OS]domain.Target{os: {Exports: map[string]string{"bin": "/bin/dep"}}},
	}
	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			os: {Tools: []domain.DependencyEdge{{Namespace: depNs}}},
		},
	}

	vault := &mocks.Vault{WorkDirValue: "/workdir"}
	axRuntime := newTestAsynxRuntimeForVars(t)

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n == depNs {
			return depArrow, nil
		}
		return arrow, nil
	}

	vars, err := assemblerinternal.NewVariables(getArrow, axRuntime, vault, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	assert.Equal(t, "/bin/dep", vars[depNs.String()+".bin"])
}

func TestVariables_Resolve_DepNotFound_Skipped(
	t *testing.T,
) {
	ns := testNsForVars()
	depNs := domain.Namespace("github.com/user/dep")
	os := domain.OSDarwinARM64

	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			os: {Tools: []domain.DependencyEdge{{Namespace: depNs}}},
		},
	}
	axRuntime := newTestAsynxRuntimeForVars(t)

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n == depNs {
			return nil, asynxModels.ErrNotFound
		}
		return arrow, nil
	}

	vars, err := assemblerinternal.NewVariables(getArrow, axRuntime, nil, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	assert.NotNil(t, vars)
}

func TestVariables_Resolve_GetArrowUnexpectedError_Logged(
	t *testing.T,
) {
	ns := testNsForVars()
	depNs := domain.Namespace("github.com/user/dep")
	os := domain.OSDarwinARM64

	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			os: {Tools: []domain.DependencyEdge{{Namespace: depNs}}},
		},
	}
	axRuntime := newTestAsynxRuntimeForVars(t)

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n == depNs {
			return nil, errors.New("unexpected db error")
		}
		return arrow, nil
	}

	vars, err := assemblerinternal.NewVariables(getArrow, axRuntime, nil, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	assert.NotNil(t, vars)
}

func TestVariables_Resolve_DepExport_RelativePath_WithInstallPath(
	t *testing.T,
) {
	ns := testNsForVars()
	depFullNs := domain.Namespace("github.com/user/dep@v1")
	depBareNs := domain.Namespace("github.com/user/dep")
	os := domain.OSDarwinARM64

	depArrow := &domain.Arrow{
		Namespace: depFullNs,
		Targets:   map[domain.OS]domain.Target{os: {Exports: map[string]string{"bin": "./bin/dep"}}},
	}
	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			os: {Tools: []domain.DependencyEdge{{Namespace: depFullNs}}},
		},
	}

	vault := &mocks.Vault{WorkDirValue: "/home/user/quiver"}
	axRuntime := newTestAsynxRuntimeForVars(t)

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n == depFullNs {
			return depArrow, nil
		}
		return arrow, nil
	}

	vars, err := assemblerinternal.NewVariables(getArrow, axRuntime, vault, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("/home/user/quiver", "bin/dep"), vars[depBareNs.String()+".bin"])
}

func TestVariables_Resolve_DepExport_BareEdgeNamespace_WorkDirUsesResolvedDepNamespace(
	t *testing.T,
) {
	ns := testNsForVars()
	depBareNs := domain.Namespace("github.com/rabbytesoftware/quiver.essentials/appimage-runtime")
	depResolvedNs := domain.Namespace("github.com/rabbytesoftware/quiver.essentials/appimage-runtime@master")
	os := domain.OSDarwinARM64

	depArrow := &domain.Arrow{
		Namespace: depResolvedNs,
		Targets:   map[domain.OS]domain.Target{os: {Exports: map[string]string{"extract": "./appimage-extract.sh"}}},
	}
	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			os: {Tools: []domain.DependencyEdge{{Namespace: depBareNs}}},
		},
	}

	vault := &mocks.Vault{WorkDirValue: "/home/user/.quiver/namespaces/github.com/rabbytesoftware/quiver.essentials/appimage-runtime@master"}
	axRuntime := newTestAsynxRuntimeForVars(t)

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n == depBareNs {
			return depArrow, nil
		}
		return arrow, nil
	}

	vars, err := assemblerinternal.NewVariables(getArrow, axRuntime, vault, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	require.Len(t, vault.WorkDirNamespaces, 2)
	assert.Equal(t, depResolvedNs, vault.WorkDirNamespaces[1])
	assert.Equal(t, filepath.Join(vault.WorkDirValue, "appimage-extract.sh"), vars[depBareNs.String()+".extract"])
}

func TestVariables_Resolve_DepNoTarget_Skipped(
	t *testing.T,
) {
	ns := testNsForVars()
	depNs := domain.Namespace("github.com/user/dep@v1")
	os := domain.OSDarwinARM64
	otherOS := domain.OSLinuxAMD64

	depArrow := &domain.Arrow{
		Namespace: depNs,
		Targets:   map[domain.OS]domain.Target{otherOS: {Exports: map[string]string{"bin": "/bin/dep"}}},
	}
	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			os: {Tools: []domain.DependencyEdge{{Namespace: depNs}}},
		},
	}

	axRuntime := newTestAsynxRuntimeForVars(t)

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n == depNs {
			return depArrow, nil
		}
		return arrow, nil
	}

	vars, err := assemblerinternal.NewVariables(getArrow, axRuntime, nil, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	_, hasExport := vars[depNs.String()+".bin"]
	assert.False(t, hasExport)
}

func TestVariables_Resolve_VaultWorkDirError_Skipped(
	t *testing.T,
) {
	ns := testNsForVars()
	depFullNs := domain.Namespace("github.com/user/dep@v1")
	depBareNs := domain.Namespace("github.com/user/dep")
	os := domain.OSDarwinARM64

	depArrow := &domain.Arrow{
		Namespace: depFullNs,
		Targets:   map[domain.OS]domain.Target{os: {Exports: map[string]string{"bin": "./bin/dep"}}},
	}
	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			os: {Tools: []domain.DependencyEdge{{Namespace: depFullNs}}},
		},
	}

	vault := depFailingVault{Vault: &mocks.Vault{}, own: ns}
	axRuntime := newTestAsynxRuntimeForVars(t)

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n == depFullNs {
			return depArrow, nil
		}
		return arrow, nil
	}

	vars, err := assemblerinternal.NewVariables(getArrow, axRuntime, vault, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)
	require.NoError(t, err)
	_, hasInstallPath := vars[depBareNs.String()+".INSTALL_PATH"]
	assert.False(t, hasInstallPath)
	assert.Equal(t, "./bin/dep", vars[depBareNs.String()+".bin"])
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

type setStoredVarsCommand struct {
	ns         domain.Namespace
	storedVars map[string]string
}

func (c *setStoredVarsCommand) AggregateID() string  { return c.ns.String() }
func (c *setStoredVarsCommand) EventName() string    { return "runtime.vars_set." + c.ns.String() }
func (c *setStoredVarsCommand) ShouldSnapshot() bool { return true }
func (c *setStoredVarsCommand) Validate(_ *domainRuntime.ArrowRuntime) error {
	return nil
}

func (c *setStoredVarsCommand) EmitEvent(_ *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:   c.ns,
		State: domain.ArrowStateReady,
		LastReturn: &domainRuntime.Return{
			Method:    domain.MethodInstall,
			Outcome:   domainRuntime.ExecutionOutcomeSuccess,
			Variables: c.storedVars,
		},
	}
}

func TestVariables_Resolve_ReservedUserVars_KeepTheComputedValue(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{Namespace: ns}
	os := domain.OSDarwinARM64
	vault := &mocks.Vault{WorkDirValue: "/tmp/workdir"}
	axRuntime := newTestAsynxRuntimeForVars(t)

	userVars := make(map[string]string, len(domain.ReservedVariableNames()))
	for _, name := range domain.ReservedVariableNames() {
		userVars[name] = "hijacked"
	}
	userVars["PORT"] = "8080"

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, vault, &mocks.Netbridge{}, nil, os).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), userVars,
	)
	require.NoError(t, err)

	assert.Equal(t, "/tmp/workdir", vars[domain.VarWorkdir])
	assert.Equal(t, "/tmp/workdir", vars[domain.VarInstallPath])
	assert.Equal(t, ns.String(), vars[domain.VarArrowNamespace])
	assert.Equal(t, os.String(), vars[domain.VarPlatform])
	assert.Equal(t, "v1.0.0", vars[domain.VarRef])
	assert.Equal(t, "8080", vars["PORT"])
}

func TestVariables_Resolve_ReservedUserVar_WithoutVault_IsStillDropped(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{Namespace: ns}
	axRuntime := newTestAsynxRuntimeForVars(t)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, domain.OSDarwinARM64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), map[string]string{domain.VarWorkdir: "/etc"},
	)
	require.NoError(t, err)

	assert.NotContains(t, vars, domain.VarWorkdir)
}

// stepsUnderTest gives a test the step list ResolveVariables now scans to
// decide what is required. It references every variable the arrow declares,
// which is what these tests assumed implicitly before required-ness became
// per-method: each one is about the LAYERS that resolve a value, not about
// which lifecycle happens to read it.
func stepsUnderTest(arrow *domain.Arrow) []domainStep.Step {
	if arrow == nil {
		return nil
	}
	command := ""
	for _, v := range arrow.Variables {
		command += "${" + v.Name + "} "
	}
	return []domainStep.Step{
		domainStep.NewRunStep("every declared variable", command, false, "10s", true),
	}
}

func TestVariables_Resolve_UnreferencedRequiredVar_NotDemanded(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{
			{Name: "QUIVER_RELEASE_ASSET_URL", Default: ""},
			{Name: "APPIMAGE_PATH", Default: "/opt/Quiver.AppImage"},
		},
	}
	uninstallSteps := []domainStep.Step{
		domainStep.NewRunStep("remove it", `rm -f "${APPIMAGE_PATH}"`, false, "2m", true),
	}

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), newTestAsynxRuntimeForVars(t), nil, &mocks.Netbridge{}, nil, domain.OSLinuxAMD64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute,
		uninstallSteps, nil,
	)

	require.NoError(t, err)
	assert.Equal(t, "/opt/Quiver.AppImage", vars["APPIMAGE_PATH"])
}

func TestVariables_Resolve_ReferencedRequiredVar_StillDemanded(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{{Name: "QUIVER_RELEASE_ASSET_URL", Default: ""}},
	}
	updateSteps := []domainStep.Step{
		domainStep.NewFetchStep("download", "${QUIVER_RELEASE_ASSET_URL}", "./x", "", "10m", true),
	}

	_, err := assemblerinternal.NewVariables(testGetArrow(arrow), newTestAsynxRuntimeForVars(t), nil, &mocks.Netbridge{}, nil, domain.OSLinuxAMD64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, updateSteps, nil,
	)

	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMissingVariable)
	assert.Contains(t, err.Error(), "QUIVER_RELEASE_ASSET_URL")
}

func TestVariables_Resolve_ReferencedRequiredVar_SuppliedByCaller(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{{Name: "QUIVER_RELEASE_ASSET_URL", Default: ""}},
	}
	updateSteps := []domainStep.Step{
		domainStep.NewFetchStep("download", "${QUIVER_RELEASE_ASSET_URL}", "./x", "", "10m", true),
	}

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), newTestAsynxRuntimeForVars(t), nil, &mocks.Netbridge{}, nil, domain.OSLinuxAMD64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, updateSteps, map[string]string{"QUIVER_RELEASE_ASSET_URL": "https://example.invalid/asset"},
	)

	require.NoError(t, err)
	assert.Equal(t, "https://example.invalid/asset", vars["QUIVER_RELEASE_ASSET_URL"])
}

func TestVariables_Resolve_RequiredVar_NotCarriedForward(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{{Name: "QUIVER_RELEASE_ASSET_URL", Default: ""}},
	}
	updateSteps := []domainStep.Step{
		domainStep.NewFetchStep("download", "${QUIVER_RELEASE_ASSET_URL}", "./x", "", "10m", true),
	}
	axRuntime := newTestAsynxRuntimeForVars(t)

	_, err := axRuntime.Send(context.Background(), &setStoredVarsCommand{
		ns:         ns,
		storedVars: map[string]string{"QUIVER_RELEASE_ASSET_URL": "https://example.test/OLD.AppImage"},
	})
	require.NoError(t, err)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, domain.OSLinuxAMD64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, updateSteps, nil,
	)

	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMissingVariable)
	assert.Contains(t, err.Error(), "QUIVER_RELEASE_ASSET_URL")
	assert.Nil(t, vars)
}

func TestVariables_Resolve_RequiredVar_CallerValueWinsOverStored(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{{Name: "QUIVER_RELEASE_ASSET_URL", Default: ""}},
	}
	updateSteps := []domainStep.Step{
		domainStep.NewFetchStep("download", "${QUIVER_RELEASE_ASSET_URL}", "./x", "", "10m", true),
	}
	axRuntime := newTestAsynxRuntimeForVars(t)

	_, err := axRuntime.Send(context.Background(), &setStoredVarsCommand{
		ns:         ns,
		storedVars: map[string]string{"QUIVER_RELEASE_ASSET_URL": "https://example.test/OLD.AppImage"},
	})
	require.NoError(t, err)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, domain.OSLinuxAMD64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, updateSteps, map[string]string{"QUIVER_RELEASE_ASSET_URL": "https://example.test/NEW.AppImage"},
	)

	require.NoError(t, err)
	assert.Equal(t, "https://example.test/NEW.AppImage", vars["QUIVER_RELEASE_ASSET_URL"])
}

func TestVariables_Resolve_DefaultedVar_StillCarriedForward(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{{Name: "PORT", Default: "25565"}},
	}
	axRuntime := newTestAsynxRuntimeForVars(t)

	_, err := axRuntime.Send(context.Background(), &setStoredVarsCommand{
		ns:         ns,
		storedVars: map[string]string{"PORT": "25570"},
	})
	require.NoError(t, err)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, domain.OSLinuxAMD64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, stepsUnderTest(arrow), nil,
	)

	require.NoError(t, err)
	assert.Equal(t, "25570", vars["PORT"], "a remembered value must still beat the manifest default")
}

func TestVariables_Resolve_UndeclaredStoredVar_StillCarriedForward(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{{Name: "QUIVER_RELEASE_ASSET_URL", Default: ""}},
	}
	axRuntime := newTestAsynxRuntimeForVars(t)

	_, err := axRuntime.Send(context.Background(), &setStoredVarsCommand{
		ns: ns,
		storedVars: map[string]string{
			"QUIVER_RELEASE_ASSET_URL": "https://example.test/OLD.AppImage",
			"SOMETHING_ELSE":           "kept",
		},
	})
	require.NoError(t, err)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, domain.OSLinuxAMD64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, []domainStep.Step{domainStep.NewRunStep("noop", "true", false, "10s", true)}, nil,
	)

	require.NoError(t, err)
	assert.Equal(t, "kept", vars["SOMETHING_ELSE"])
	assert.NotContains(t, vars, "QUIVER_RELEASE_ASSET_URL",
		"a required variable must not reappear from the previous execution")
}

func TestVariables_Resolve_ComputedValuesNeverCarriedForward(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Resolved:  domain.Resolved{Ref: "v1.3.0", Commit: "c130"},
		Variables: []domain.Variable{{Name: "CHANNEL_CHOICE", Default: "a"}},
	}
	axRuntime := newTestAsynxRuntimeForVars(t)

	_, err := axRuntime.Send(context.Background(), &setStoredVarsCommand{
		ns: ns,
		storedVars: map[string]string{
			domain.VarRef:                      "v1.2.0",
			domain.VarWorkdir:                  "/old/workdir",
			domain.VarInstallPath:              "/old/workdir",
			domain.VarArrowNamespace:           "github.com/other/row@v1",
			domain.VarPlatform:                 "windows/amd64",
			"github.com/dep/tool.INSTALL_PATH": "/old/dep",
			"github.com/dep/tool.bin":          "/old/dep/bin",
			"CHANNEL_CHOICE":                   "b",
			"UNDECLARED_BUT_REMEMBERED":        "kept",
		},
	})
	require.NoError(t, err)

	vars, err := assemblerinternal.NewVariables(testGetArrow(arrow), axRuntime, nil, &mocks.Netbridge{}, nil, domain.OSLinuxAMD64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, []domainStep.Step{domainStep.NewRunStep("noop", "true", false, "10s", true)}, nil,
	)

	require.NoError(t, err)
	assert.Equal(t, "v1.3.0", vars[domain.VarRef], "${REF} is the row's resolved ref, never the last run's")
	assert.Equal(t, ns.String(), vars[domain.VarArrowNamespace])
	assert.Equal(t, domain.OSLinuxAMD64.String(), vars[domain.VarPlatform])
	assert.NotContains(t, vars, domain.VarWorkdir, "no vault, no workdir: an old path must not stand in")
	assert.NotContains(t, vars, domain.VarInstallPath)
	assert.NotContains(t, vars, "github.com/dep/tool.INSTALL_PATH", "dependency values are computed from the dependency")
	assert.NotContains(t, vars, "github.com/dep/tool.bin")
	assert.Equal(t, "b", vars["CHANNEL_CHOICE"], "a declared answer is still remembered")
	assert.Equal(t, "kept", vars["UNDECLARED_BUT_REMEMBERED"])
}

type depFailingVault struct {
	*mocks.Vault
	own domain.Namespace
}

func (v depFailingVault) WorkDir(_ context.Context, ns domain.Namespace) (string, error) {
	if ns == v.own {
		return "/work/own", nil
	}
	return "", errors.New("vault unavailable")
}

func TestVariables_Resolve_OwnWorkDirError_IsFatal(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{Namespace: ns}
	boom := errors.New("disk gone")

	_, err := assemblerinternal.NewVariables(testGetArrow(arrow), newTestAsynxRuntimeForVars(t), &mocks.Vault{WorkDirErr: boom}, &mocks.Netbridge{}, nil, domain.OSLinuxAMD64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, nil, nil,
	)

	require.ErrorIs(t, err, boom)
}

func TestVariables_Resolve_ReferencedRequiredVarGivenEmpty_IsMissingAndNamed(
	t *testing.T,
) {
	ns := testNsForVars()
	arrow := &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{{Name: "QUIVER_RELEASE_ASSET_URL", Default: ""}},
	}
	updateSteps := []domainStep.Step{
		domainStep.NewFetchStep("download", "${QUIVER_RELEASE_ASSET_URL}", "./x", "", "10m", true),
	}

	_, err := assemblerinternal.NewVariables(testGetArrow(arrow), newTestAsynxRuntimeForVars(t), nil, &mocks.Netbridge{}, nil, domain.OSLinuxAMD64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, updateSteps, map[string]string{"QUIVER_RELEASE_ASSET_URL": ""},
	)

	require.ErrorIs(t, err, apperrors.ErrMissingVariable)
	assert.Contains(t, err.Error(), "QUIVER_RELEASE_ASSET_URL")
}

type fakeSockets struct {
	path  string
	err   error
	asked []domain.Namespace
}

func (f *fakeSockets) Prepare(ns domain.Namespace) (string, error) {
	f.asked = append(f.asked, ns)
	return f.path, f.err
}

func resolveUI(
	t *testing.T,
	socks assemblerinternal.SocketProvider,
	steps []domainStep.Step,
	userVars map[string]string,
) (map[string]string, error) {
	t.Helper()
	ns := testNsForVars()
	arrow := &domain.Arrow{Namespace: ns}
	return assemblerinternal.NewVariables(testGetArrow(arrow), newTestAsynxRuntimeForVars(t), nil, &mocks.Netbridge{}, socks, domain.OSDarwinARM64).Resolve(
		context.Background(), ns, arrow, domain.MethodExecute, steps, userVars,
	)
}

func resolveWithSockets(
	t *testing.T,
	socks assemblerinternal.SocketProvider,
	steps []domainStep.Step,
) map[string]string {
	t.Helper()
	return resolveWithUserVars(t, socks, steps, nil)
}

func resolveWithUserVars(
	t *testing.T,
	socks assemblerinternal.SocketProvider,
	steps []domainStep.Step,
	userVars map[string]string,
) map[string]string {
	t.Helper()
	vars, err := resolveUI(t, socks, steps, userVars)
	require.NoError(t, err)
	return vars
}

func resolveErr(
	t *testing.T,
	socks assemblerinternal.SocketProvider,
	steps []domainStep.Step,
) error {
	t.Helper()
	_, err := resolveUI(t, socks, steps, nil)
	return err
}

func TestVariables_Resolve_ProvisionsArrowUIListen(
	t *testing.T,
) {
	socks := &fakeSockets{path: "/run/abc.sock"}
	steps := []domainStep.Step{domainStep.NewRunStep("chat", "./chat", false, "", true).WithUI(domainStep.UIOptions{Listen: []string{"unix"}})}

	vars := resolveWithSockets(t, socks, steps)

	require.Equal(t, "/run/abc.sock", vars[domain.VarArrowUIListen])
	require.Equal(t, []domain.Namespace{testNsForVars()}, socks.asked)
}

func TestVariables_Resolve_StaticUINoSocket(
	t *testing.T,
) {
	socks := &fakeSockets{path: "/run/abc.sock"}
	steps := []domainStep.Step{domainStep.NewRunStep("keepalive", "./keep", false, "", true).WithUI(domainStep.UIOptions{Static: "./dist"})}

	vars := resolveWithSockets(t, socks, steps)

	require.NotContains(t, vars, domain.VarArrowUIListen)
	require.Empty(t, socks.asked)
}

func TestVariables_Resolve_DefaultListenUIProvisionsSocket(
	t *testing.T,
) {
	socks := &fakeSockets{path: "/run/abc.sock"}
	steps := []domainStep.Step{domainStep.NewRunStep("chat", "./chat", false, "", true).WithUI(domainStep.UIOptions{})}

	vars := resolveWithSockets(t, socks, steps)

	require.Equal(t, "/run/abc.sock", vars[domain.VarArrowUIListen])
}

func TestVariables_Resolve_RunWithoutUINoSocket(
	t *testing.T,
) {
	socks := &fakeSockets{path: "/run/abc.sock"}
	steps := []domainStep.Step{domainStep.NewRunStep("plain", "./x", false, "", true)}

	vars := resolveWithSockets(t, socks, steps)

	require.NotContains(t, vars, domain.VarArrowUIListen)
	require.Empty(t, socks.asked)
}

func TestVariables_Resolve_NoSocketProviderNoSocket(
	t *testing.T,
) {
	steps := []domainStep.Step{domainStep.NewRunStep("chat", "./chat", false, "", true).WithUI(domainStep.UIOptions{Listen: []string{"unix"}})}

	vars := resolveWithSockets(t, nil, steps)

	require.NotContains(t, vars, domain.VarArrowUIListen)
}

func TestVariables_Resolve_UserCannotOverrideArrowUIListen(
	t *testing.T,
) {
	socks := &fakeSockets{path: "/run/abc.sock"}
	steps := []domainStep.Step{domainStep.NewRunStep("chat", "./chat", false, "", true).WithUI(domainStep.UIOptions{Listen: []string{"unix"}})}

	vars := resolveWithUserVars(t, socks, steps, map[string]string{domain.VarArrowUIListen: "/evil"})

	require.Equal(t, "/run/abc.sock", vars[domain.VarArrowUIListen])
}

func TestVariables_Resolve_PrepareErrorPropagates(
	t *testing.T,
) {
	prepareErr := errors.New("path too long")
	socks := &fakeSockets{err: prepareErr}
	steps := []domainStep.Step{domainStep.NewRunStep("chat", "./chat", false, "", true).WithUI(domainStep.UIOptions{Listen: []string{"unix"}})}

	require.ErrorIs(t, resolveErr(t, socks, steps), prepareErr)
}

func TestVariables_Resolve_SocketPathTooLongIsAConfigError(
	t *testing.T,
) {
	socks := &fakeSockets{err: fmt.Errorf("%w: 108 bytes (max 107): /x", surface.ErrPathTooLong)}
	steps := []domainStep.Step{domainStep.NewRunStep("chat", "./chat", false, "", true).WithUI(domainStep.UIOptions{Listen: []string{"unix"}})}

	err := resolveErr(t, socks, steps)

	require.ErrorIs(t, err, apperrors.ErrInvalidConfig)
	require.ErrorIs(t, err, surface.ErrPathTooLong)
	require.Contains(t, err.Error(), "108 bytes")
}
