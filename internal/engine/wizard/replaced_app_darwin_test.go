package wizard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/mocks"
)

const replacedApp domain.Namespace = "github.com/acme/replaced@v1"

func bringBundle(
	t *testing.T,
	w Wizard,
	workdir string,
	name string,
) string {
	t.Helper()
	program := filepath.Join(workdir, name+".app", "Contents", "MacOS", name)
	raw, err := os.ReadFile(os.Args[0])
	require.NoError(t, err)
	mocks.WriteFile(t, program, string(raw), 0o700)
	expose := domain.Expose{Desktop: []domain.ExposeEntry{{Name: name, Path: "${WORKDIR}/" + name + ".app"}}}
	placed, err := w.(*wizard).shelf.Apply(t.Context(), replacedApp, workdir, expose, domain.ArrowMedia{})
	require.NoError(t, err)
	require.Len(t, placed.Entries, 1)
	return filepath.Join(placed.Entries[0].Location, "Contents", "MacOS", name)
}

func TestWizard_Detect_AnAppOpenedBeforeItWasReplaced(
	t *testing.T,
) {
	for name, later := range map[string]string{"by one of the same name": "Editor", "by one of another name": "Studio"} {
		t.Run(name, func(
			t *testing.T,
		) {
			home := t.TempDir()
			w, err := New(nil, testExtractMaxBytes, WithSandboxHome(home))
			require.NoError(t, err)
			workdir := filepath.Join(home, "namespaces", filepath.FromSlash(replacedApp.String()))
			require.NoError(t, os.MkdirAll(workdir, 0o700))
			child := startWaiter(t, bringBundle(t, w, workdir, "Editor"))
			aside := filepath.Join(home, "Applications", "Editor.app.quiver-old2")

			bringBundle(t, w, workdir, later)

			assert.DirExists(t, aside)
			assert.Equal(t, []domainRuntime.ProcessID{child.process}, detected(t, w, workdir, later))
			child.quit()
			assert.Empty(t, detected(t, w, workdir, later))
			bringBundle(t, w, workdir, later)
			assert.NoDirExists(t, aside)
		})
	}
}

func detected(
	t *testing.T,
	w Wizard,
	workdir string,
	name string,
) (running []domainRuntime.ProcessID) {
	t.Helper()
	found, err := w.Detect(t.Context(), []DetectRequest{
		{Namespace: replacedApp, WorkDir: workdir, Desktop: []domain.ExposeEntry{{Name: name, Path: "auto"}}},
	})
	require.NoError(t, err)
	for _, detection := range found {
		running = append(running, detection.Process.ProcessID)
	}
	return running
}

func TestWizard_Detect_AProgramOpenedBeforeItsFileWasReplaced(
	t *testing.T,
) {
	for name, later := range map[string]string{"by one of the same name": "Editor", "by one of another name": "Studio"} {
		t.Run(name, func(
			t *testing.T,
		) {
			home := t.TempDir()
			w, err := New(nil, testExtractMaxBytes, WithSandboxHome(home))
			require.NoError(t, err)
			workdir, program := installApp(t, w, home, replacedApp, "Editor")
			child := startWaiter(t, program)

			_ = os.Remove(filepath.Join(workdir, "Editor"))
			installApp(t, w, home, replacedApp, later)

			assert.Equal(t, []domainRuntime.ProcessID{child.process}, detected(t, w, workdir, later))
		})
	}
}
