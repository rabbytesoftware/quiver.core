package wizard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/mocks"
)

func TestNew(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)
	require.NotNil(t, w)
	assert.Implements(t, (*Wizard)(nil), w)
}

func TestStart_EmptySteps(t *testing.T) {
	w := newTestWizard(t)
	rec := runSync(context.Background(), w, newTestReq())

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Empty(t, rec.Started)
	assert.Empty(t, rec.Completed)
	assert.Empty(t, rec.Failed)
}

func TestStart_SingleRunStep(t *testing.T) {
	w := newTestWizard(t)
	s := domainstep.NewRunStep("echo", "echo hello", false, "5s", true)

	rec := runSync(context.Background(), w, newTestReq(s))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Started)
	assert.Equal(t, []int{0}, rec.Completed)
	assert.Empty(t, rec.Failed)
}

func TestWizard_Shutdown_ItsTimeIsOver_StillEndsWhatRunsAndAdmitsNobody(
	t *testing.T,
) {
	w := newTestWizard(t)
	install := waitingRequest()
	install.Method = domain.MethodInstall
	run := w.Start(t.Context(), install)
	awaitProgram(run, 1)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	assert.Contains(t, []error{nil, context.Canceled}, w.Shutdown(ctx))

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, collectEvents(run).Outcome)
	assert.ErrorIs(t, w.Probe(t.Context(), waitingRequest()), ErrShuttingDown)
}

func TestProbe_AfterShutdown_Refused(
	t *testing.T,
) {
	w := newTestWizard(t)
	require.NoError(t, w.Shutdown(context.Background()))

	err := w.Probe(context.Background(), newTestReq(
		domainstep.NewRunStep("detect", "exit 0", false, "5s", true),
	))

	require.ErrorIs(t, err, ErrShuttingDown)
}

// ─── Probe ───────────────────────────────────────────────────────────────────

func TestProbe_DetectsOnlyWhatEveryStepFinds(
	t *testing.T,
) {
	found := domainstep.NewRunStep("first", "exit 0", false, "5s", true)
	tests := map[string]struct {
		steps []domainstep.Step
		want  error
	}{
		"every step succeeds": {[]domainstep.Step{found, domainstep.NewRunStep("second", "echo found", false, "5s", true)}, nil},
		"no steps":            {nil, ErrVacuousProbe},
		"an unknown step":     {[]domainstep.Step{mocks.Step{TypeVal: "unknown"}}, ErrUnknownStepType},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.ErrorIs(t, newTestWizard(t).Probe(t.Context(), newTestReq(tc.steps...)), tc.want)
		})
	}
}

func TestProbe_EmptyCommandAfterGoodStep_IsRejectedBeforeAnyStepRuns(
	t *testing.T,
) {
	w := newTestWizard(t)
	marker := filepath.Join(t.TempDir(), "ran")

	err := w.Probe(context.Background(), newTestReq(
		domainstep.NewRunStep("first", "touch "+marker, false, "5s", true),
		domainstep.NewRunStep("second", "", false, "5s", true),
	))

	assert.ErrorIs(t, err, ErrVacuousProbe)
	assert.NoFileExists(t, marker, "the empty step is rejected before any step runs")
}

func TestProbe_ExpandsVariables(
	t *testing.T,
) {
	w := newTestWizard(t)
	marker := filepath.Join(t.TempDir(), "marker")
	require.NoError(t, os.WriteFile(marker, []byte("x"), 0o600))

	command := "test -f ${MARKER}"
	if goruntime.GOOS == "windows" {
		command = "type ${MARKER}"
	}
	req := newTestReq(domainstep.NewRunStep("detect", command, false, "5s", true))
	req.Variables = map[string]string{"MARKER": marker}

	assert.NoError(t, w.Probe(context.Background(), req))
}

func TestProbe_ShutdownCancelsInFlight(
	t *testing.T,
) {
	w := newTestWizard(t)
	long := newAwaiting(t)
	errs := make(chan error, 1)
	go func() { errs <- w.Probe(context.Background(), newTestReq(long.step)) }()
	long.started(t)

	require.NoError(t, w.Shutdown(context.Background()), "Shutdown must wait for the in-flight probe")

	require.Error(t, <-errs, "a cancelled probe never detects")
}

func TestPlan_ExposesTheTargetOfTheGivenOS(
	t *testing.T,
) {
	arrow := &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{Media: domain.ArrowMedia{Icon: "icon.png"}},
		Targets: map[domain.OS]domain.Target{
			domain.OSLinuxAMD64: {Expose: domain.Expose{CLI: []domain.ExposeEntry{{Name: "tool", Path: "bin/tool"}}}},
		},
	}
	run := domainstep.NewRunStep("r", "true", false, "", true)
	want := domainstep.NewExposeStep("cli", "tool", "bin/tool")
	want.MediaIcon = "icon.png"

	assert.Equal(t, []domainstep.Step{run, want}, Plan(domain.MethodInstall, arrow, domain.OSLinuxAMD64, []domainstep.Step{run}))
	assert.Equal(t, []domainstep.Step{run}, Plan(domain.MethodInstall, arrow, domain.OSDarwinARM64, []domainstep.Step{run}))
}

func TestStart_FetchChecksumMismatch_FailedEventCarriesSentinel(
	t *testing.T,
) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	fetch := domainstep.NewFetchStep("fetch", srv.URL, filepath.Join(dir, "asset"), "sha256:"+zeroDigest, "", true)
	req := newTestReq(fetch)
	req.WorkDir = dir

	var failure error
	exec := newTestWizard(t).Start(context.Background(), req)
	for e := range exec.Events() {
		e.Answer(nil)
		if e.Kind == EventKindStepFailed {
			failure = e.Err
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, exec.Outcome())
	require.Error(t, failure)
	assert.ErrorIs(t, failure, ErrChecksumMismatch)
}

const zeroDigest = "0000000000000000000000000000000000000000000000000000000000000000"

func TestWizard_PathStatus_StaysInTheSandbox(
	t *testing.T,
) {
	if goruntime.GOOS == "windows" {
		t.Skip("exposes command folders on the user Path instead of symlinks")
	}
	home := t.TempDir()
	bin, err := paths.BinAt(home)
	require.NoError(t, err)
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(home))
	require.NoError(t, err)

	status, err := w.PathStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, bin, status.BinDir)

	status, err = w.SetupPath(context.Background())
	require.NoError(t, err)
	assert.Equal(t, bin, status.BinDir)
	for _, f := range status.Files {
		rel, err := filepath.Rel(home, f)
		require.NoError(t, err)
		assert.NotContains(t, rel, "..")
	}
}
