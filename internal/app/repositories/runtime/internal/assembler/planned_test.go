package assembler_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type fakeSurface struct {
	readySpec surface.Spec
	readyPath string
	cleaned   []domain.Namespace
}

func (f *fakeSurface) SocketPath(
	domain.Namespace,
) string {
	return ""
}

func (f *fakeSurface) Prepare(
	domain.Namespace,
) (string, error) {
	return "", nil
}

func (f *fakeSurface) Handler(
	surface.Spec,
) (http.Handler, error) {
	return nil, surface.ErrNoSurface
}

func (f *fakeSurface) Cleanup(
	ns domain.Namespace,
) {
	f.cleaned = append(f.cleaned, ns)
}

func (f *fakeSurface) Ready(
	_ context.Context,
	spec surface.Spec,
	path string,
) bool {
	f.readySpec = spec
	f.readyPath = path
	return true
}

func TestSurfaceHooks_DelegateToTheSurfaceEngine(
	t *testing.T,
) {
	surfaces := &fakeSurface{}
	ready, closeSurface := assembler.SurfaceHooks(surfaces)
	ns := domain.Namespace("github.com/user/chat@v1.0.0")

	require.True(t, ready(t.Context(), ns, domainRuntime.Surface{
		Mode: domainRuntime.SurfaceModeStatic,
		Path: "/index.html",
		Dir:  "/srv/dist",
	}))
	closeSurface(ns)

	assert.Equal(t, surface.Spec{Mode: domainRuntime.SurfaceModeStatic, Namespace: ns, Dir: "/srv/dist"}, surfaces.readySpec)
	assert.Equal(t, "/index.html", surfaces.readyPath)
	assert.Equal(t, []domain.Namespace{ns}, surfaces.cleaned)
}

func TestSurfaceHooks_NoEngineLeavesThemUnset(
	t *testing.T,
) {
	ready, closeSurface := assembler.SurfaceHooks(nil)

	assert.Nil(t, ready)
	assert.Nil(t, closeSurface)
}

func opensGamePort(
	arrow domain.Arrow,
	_ domain.Target,
	method string,
) []string {
	return []string{arrow.Namespace.String() + " " + method}
}

func TestNewPlanned_AddsTheStepsTheWizardPlans(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/tool@v1.0.0")
	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			domain.OSDarwinARM64: {Expose: domain.Expose{CLI: []domain.ExposeEntry{{Name: "tool", Path: "bin/tool"}}}},
		},
	}
	assembled := domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)}
	inner := &runtimeMocks.MockAssembler{
		AssembleFn: func(
			context.Context,
			domain.Namespace,
			string,
			map[string]string,
		) (domainRuntime.ResolvedExecution, error) {
			return domainRuntime.ResolvedExecution{Steps: assembled, WorkDir: "/work"}, nil
		},
	}
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return arrow, nil }

	planned := assembler.NewPlanned(inner, getArrow, opensGamePort, domain.OSDarwinARM64)
	order := domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodInstall}

	resolved, err := planned.Assemble(t.Context(), order)
	require.NoError(t, err)
	preview, err := planned.Preview(t.Context(), order)

	require.NoError(t, err)
	assert.Equal(t, "/work", resolved.WorkDir)
	assert.Equal(t, []string{"github.com/user/tool@v1.0.0 _install"}, resolved.Opens)
	assert.Equal(t, wizard.Plan(domain.MethodInstall, arrow, domain.OSDarwinARM64, assembled), resolved.Steps)
	assert.Greater(t, len(resolved.Steps), len(assembled))
	assert.Equal(t, resolved, preview)
}

func TestNewPlanned_ErrorsPassThrough(
	t *testing.T,
) {
	testCases := []struct {
		name        string
		assembleErr error
		arrowErr    error
	}{
		{name: "assembling fails", assembleErr: assert.AnError},
		{name: "reading the arrow fails", arrowErr: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			planned := assembler.NewPlanned(assemblingFails(tc.assembleErr), readingFails(tc.arrowErr), opensGamePort, domain.OSDarwinARM64)

			order := domainRuntime.RunOrder{Namespace: "github.com/user/tool@v1.0.0", Method: domain.MethodInstall}

			_, err := planned.Assemble(t.Context(), order)
			_, previewErr := planned.Preview(t.Context(), order)

			require.ErrorIs(t, previewErr, assert.AnError)
			require.ErrorIs(t, err, assert.AnError)
		})
	}
}

func assemblingFails(
	err error,
) *runtimeMocks.MockAssembler {
	return &runtimeMocks.MockAssembler{
		AssembleFn: func(
			context.Context,
			domain.Namespace,
			string,
			map[string]string,
		) (domainRuntime.ResolvedExecution, error) {
			return domainRuntime.ResolvedExecution{}, err
		},
	}
}

func readingFails(
	err error,
) func(context.Context, domain.Namespace) (*domain.Arrow, error) {
	return func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, err }
}
