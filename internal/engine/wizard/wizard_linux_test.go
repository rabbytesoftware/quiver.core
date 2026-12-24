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
	program := readerAt(t, filepath.Join(root, "browser", "browser"))
	require.NoError(t, os.MkdirAll(config, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(data, "applications"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(config, "mimeapps.list"),
		[]byte("[Default Applications]\nx-scheme-handler/http=stand-in.desktop\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(data, "applications", "stand-in.desktop"),
		[]byte("[Desktop Entry]\nExec="+program+" %u\n"), 0o600))
	return program
}

func opener(
	t *testing.T,
	browser string,
	asked pipe,
	running string,
) string {
	t.Helper()
	script, greeting := filepath.Join(t.TempDir(), "open.sh"), filepath.Join(t.TempDir(), "greeting")
	require.NoError(t, os.WriteFile(greeting, []byte("the browser runs\n"), 0o600))
	require.NoError(t, os.WriteFile(script, []byte("'"+browser+"' '"+greeting+"' '"+asked.path+"' > '"+running+"' &\n"), 0o600))
	return "sh '" + script + "'"
}

func TestExecute_OpensThePersonsBrowserAndEnds_IsOver(
	t *testing.T,
) {
	browser, asked := installBrowser(t), newPipe(t)
	w := newTestWizard(t)

	rec := runSync(t.Context(), w, methodRequest(t, domain.MethodExecute, runStep(opener(t, browser, asked, newPipe(t).path))))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	requireRunningFrom(t, w, browser)
}

func TestStop_TheAppAndTheBrowserItOpenedBothRun_OnlyTheAppEnds(
	t *testing.T,
) {
	browser, asked, running, seen := installBrowser(t), newPipe(t), newFifo(t), newPipe(t)
	w := newTestWizard(t)
	req := methodRequest(t, domain.MethodExecute, runStep(opener(t, browser, asked, running)+
		"; read line < '"+running+"' || exit 1; echo seen > '"+seen.path+"'; read line < '"+newPipe(t).path+"'"))
	run := w.Start(t.Context(), req)
	awaitProgram(run, 1)
	seen.hear(t, run.Done())

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, runSync(t.Context(), w, stopRequest(req)).Outcome)

	<-run.Done()
	requireRunningFrom(t, w, browser)
}

func TestExecute_TheArrowIsThatBrowser_IsStoppedWithAllOfIt(
	t *testing.T,
) {
	browser, asked := installBrowser(t), newPipe(t)
	named := methodRequest(t, domain.MethodExecute, runStep("cd / && '"+browser+"' '"+asked.path+"' & exit 0"))
	placed := methodRequest(t, domain.MethodExecute, runStep(opener(t, browser, asked, newPipe(t).path)))
	placed.WorkDir = filepath.Dir(browser)

	for name, req := range map[string]RunRequest{"named in its command": named, "placed by it": placed} {
		t.Run(name, func(
			t *testing.T,
		) {
			w := newTestWizard(t)
			assert.Equal(t, 2, stopWhenFollowed(t, w, req))
		})
	}
}

func stopWhenFollowed(
	t *testing.T,
	w Wizard,
	req RunRequest,
) (pids int) {
	t.Helper()
	run := w.Start(t.Context(), req)
	for ev := range run.Events() {
		ev.Answer(nil)
		if ev.Kind != EventKindPID {
			continue
		}
		if pids++; pids == 2 {
			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, runSync(t.Context(), w, stopRequest(req)).Outcome)
		}
	}
	<-run.Done()
	return pids
}
