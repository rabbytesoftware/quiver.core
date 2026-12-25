package wizard

import (
	"context"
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
)

func TestWizard_HasApp_IsWhatAnInstallReallyPlaced(
	t *testing.T,
) {
	if goruntime.GOOS != "linux" {
		t.Skip("places a desktop entry of Linux")
	}
	const place = "printf '#!/bin/sh\\n' > tool && chmod +x tool"
	testCases := []struct {
		name    string
		command string
		want    bool
	}{
		{name: "an app", command: place, want: true},
		{name: "a file that can't be started", command: "touch tool"},
		{name: "nothing", command: "true"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			home := t.TempDir()
			namespaces, err := paths.NamespacesAt(home)
			require.NoError(t, err)
			workdir := filepath.Join(namespaces, "github.com", "u", "tool@stable")
			require.NoError(t, os.MkdirAll(workdir, 0o700))
			w, err := New(nil, testExtractMaxBytes, WithSandboxHome(home))
			require.NoError(t, err)

			install := runSync(context.Background(), w, RunRequest{
				Namespace: "github.com/u/tool@stable",
				Method:    domain.MethodInstall,
				WorkDir:   workdir,
				Variables: map[string]string{domain.VarInstallPath: workdir},
				Steps: []domainstep.Step{
					domainstep.NewRunStep("Install", tc.command, false, "10s", true),
					domainstep.NewExposeStep(string(domain.ExposeKindDesktop), "Tool", "${INSTALL_PATH}/tool"),
				},
			})
			placed, err := w.HasApp(context.Background(), workdir)

			require.NoError(t, err)
			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, install.Outcome)
			assert.Equal(t, tc.want, placed)
		})
	}
}

func TestWizard_HasApp_OutsideAnArrowsFolder_SaysSo(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	placed, err := w.HasApp(context.Background(), t.TempDir())

	require.Error(t, err)
	assert.False(t, placed)
}
