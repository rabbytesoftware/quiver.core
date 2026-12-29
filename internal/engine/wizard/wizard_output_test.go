package wizard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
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
