package wizard

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

func echoStep(
	word string,
) domainstep.Step {
	return domainstep.NewRunStep("say", "echo "+word, false, "", true)
}

func printedIn(
	t *testing.T,
	home string,
) []string {
	t.Helper()
	logs, err := paths.LogsAt(home)
	require.NoError(t, err)
	files, err := filepath.Glob(filepath.Join(logs, "output", "*.log"))
	require.NoError(t, err)
	texts := make([]string, 0, len(files))
	for _, file := range files {
		printed, err := os.ReadFile(file)
		require.NoError(t, err)
		texts = append(texts, strings.Join(strings.Fields(string(printed)), " "))
	}
	return texts
}

func TestOutput_AMethodsStepsPrintIntoOneFileUntilItIsDropped(
	t *testing.T,
) {
	home := t.TempDir()
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(home))
	require.NoError(t, err)

	runSync(t.Context(), w, newTestReq(echoStep("before")))
	rec := runSync(t.Context(), w, newTestReq(echoStep("one"), echoStep("two")))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []string{"one two"}, printedIn(t, home))
	w.MoveOutput(t.Context(), newTestReq().Namespace, "github.com/u/other@v1")
	w.DropOutput(t.Context(), "github.com/u/other@v1")
	assert.Empty(t, printedIn(t, home))
}

func TestOutput_WithoutAFolderForItAMethodRunsAllTheSame(
	t *testing.T,
) {
	home := filepath.Join(t.TempDir(), "taken")
	require.NoError(t, os.WriteFile(home, nil, 0o600))
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(home))
	require.NoError(t, err)

	rec := runSync(t.Context(), w, newTestReq(echoStep("lost")))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
}

func TestResume_AnAppOpenedByHand_LeavesTheOutputOfTheLastRunAlone(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)
	ran := newTestReq(echoStep("before"))
	runSync(t.Context(), w, ran)
	own, err := os.Executable()
	require.NoError(t, err)
	runtime, err := wizrt.New()
	require.NoError(t, err)
	programs, err := runtime.OpenedFrom(t.Context(), []string{own})
	require.NoError(t, err)
	opened := RunRequest{Namespace: ran.Namespace, Method: ran.Method, PID: programs[own].PID, StartedAt: programs[own].StartedAt}
	ctx, leave := context.WithCancel(t.Context())

	followed := w.Resume(ctx, opened)
	printed, err := w.ReadOutput(t.Context(), OutputQuery{Namespace: ran.Namespace, Method: ran.Method})
	leave()
	<-followed.Done()

	require.NoError(t, err)
	assert.Equal(t, "before", strings.TrimSpace(printed.Text))
	assert.False(t, printed.Running)
}
