//go:build linux

package wizard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func installBrowser(
	t *testing.T,
) string {
	t.Helper()
	root := t.TempDir()
	config, data := filepath.Join(root, "config"), filepath.Join(root, "data")
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	program := copyOf(t, "cat", filepath.Join(root, "browser", "browser"))
	require.NoError(t, os.MkdirAll(config, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(data, "applications"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(config, "mimeapps.list"),
		[]byte("[Default Applications]\nx-scheme-handler/http=stand-in.desktop\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(data, "applications", "stand-in.desktop"),
		[]byte("[Desktop Entry]\nExec="+program+" %u\n"), 0o600))
	return program
}

func TestExecute_OpensThePersonsBrowserAndEnds_IsOver(
	t *testing.T,
) {
	browser, asked := installBrowser(t), newPipe(t)
	w := newTestWizard(t)

	rec := runSync(t.Context(), w, methodRequest(t, domain.MethodExecute, runStep("'"+browser+"' '"+asked.path+"' & exit 0")))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	requireRunningFrom(t, w, browser)
}

func TestStop_TheAppAndTheBrowserItOpenedBothRun_OnlyTheAppEnds(
	t *testing.T,
) {
	browser, asked, ready := installBrowser(t), newPipe(t), newPipe(t)
	w := newTestWizard(t)
	req := methodRequest(t, domain.MethodExecute,
		runStep("'"+browser+"' '"+asked.path+"' & echo ready > '"+ready.path+"'; read line < '"+newPipe(t).path+"'"))
	run := w.Start(t.Context(), req)
	ready.hear(t)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, runSync(t.Context(), w, stopRequest(req)).Outcome)

	<-run.Done()
	requireRunningFrom(t, w, browser)
}

func TestExecute_TheArrowIsThatBrowser_IsStoppedWithAllOfIt(
	t *testing.T,
) {
	browser, asked := installBrowser(t), newPipe(t)
	w := newTestWizard(t)
	req := methodRequest(t, domain.MethodExecute, runStep("'"+browser+"' '"+asked.path+"' & exit 0"))
	req.WorkDir = filepath.Dir(browser)
	run := w.Start(t.Context(), req)
	pids := 0
	for ev := range run.Events() {
		if ev.Kind != EventKindPID {
			continue
		}
		if pids++; pids == 2 {
			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, runSync(t.Context(), w, stopRequest(req)).Outcome)
		}
	}

	<-run.Done()
	assert.Equal(t, 2, pids)
}
