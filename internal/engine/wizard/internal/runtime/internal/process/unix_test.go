//go:build darwin || linux

package process

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func leavesOneThatWaits(
	t *testing.T,
) (*models.Config, *os.File) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wait")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	config := shell("read line < '" + path + "' & exit 7")
	door, err := os.OpenFile(path, os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = door.Close() })
	return config, door
}

func TestWait_FirstOneLeavesAnother_IsOverWhenBothHaveEnded(
	t *testing.T,
) {
	config, door := leavesOneThatWaits(t)
	proc, err := start(t.Context(), config)
	require.NoError(t, err)

	var after []domainRuntime.Process
	require.NoError(t, proc.Wait(t.Context(), func(
		process domainRuntime.Process,
	) {
		after = append(after, process)
		assert.Equal(t, stillGoing, proc.ExitCode())
		_, err := io.WriteString(door, "go\n")
		require.NoError(t, err)
	}))

	assert.Equal(t, 7, proc.ExitCode())
	require.Len(t, after, 1)
	assert.Equal(t, startedOf(proc).Group, after[0].Group)
	assert.NotEqual(t, startedOf(proc).ProcessID, after[0].ProcessID)
}

func TestWait_CancelledWhileOnlyTheOtherOneRuns_EndsIt(
	t *testing.T,
) {
	config, _ := leavesOneThatWaits(t)
	ctx, cancel := context.WithCancel(t.Context())
	proc, err := start(ctx, config)
	require.NoError(t, err)

	var left domainRuntime.Process
	require.ErrorIs(t, proc.Wait(ctx, func(
		process domainRuntime.Process,
	) {
		left = process
		cancel()
	}), context.Canceled)

	<-proc.Done()
	require.True(t, left.IsIdentified())
	assert.False(t, proclist.New().IsRunning(left.ProcessID))
}

func TestAwaitFirst_IsNoChild_SaysSo(
	t *testing.T,
) {
	assert.Error(t, awaitFirst(-2))
}

func TestArgsOf_OnlyAWrappedCommandGoesThroughTheShell(
	t *testing.T,
) {
	config := models.NewConfig([]string{"echo", "one && echo two"})
	assert.Equal(t, []string{"echo", "one && echo two"}, argsOf(config))

	config.ShellWrap = true
	assert.Equal(t, []string{"sh", "-c", "echo one && echo two"}, argsOf(config))
}

func TestAttributesOf_EveryProgramLeadsASessionOfItsOwn(
	t *testing.T,
) {
	assert.Equal(t, &syscall.SysProcAttr{Setsid: true}, attributesOf(models.NewConfig(nil)))
}

const relativesEnv = "QUIVER_PROCESS_RELATIVES"

func TestTellRelatives(
	t *testing.T,
) {
	if os.Getenv(relativesEnv) == "" {
		t.Skip("runs only as the child of TestNew_WhatTheProgramSees_IsAsIfNothingHadHeldIt")
	}
	fmt.Println(os.Getppid(), syscall.Getpgrp())
}

func TestNew_WhatTheProgramSees_IsAsIfNothingHadHeldIt(
	t *testing.T,
) {
	t.Setenv(relativesEnv, "1")
	printed, exit := printedBy(t, shell("(true <&3) 2>/dev/null && echo open; echo $0 $PPID $$; '"+os.Args[0]+"' -test.run='^TestTellRelatives$'; exit 0"))
	fields := strings.Fields(printed)

	assert.Equal(t, 0, exit)
	require.Greater(t, len(fields), 5)
	itself := fields[2]
	assert.Equal(t, []string{"sh", strconv.Itoa(os.Getpid()), itself, itself, itself}, fields[:5])
}

func TestEndsByItself_AnotherSignalThanOurs_IsNotUs(
	t *testing.T,
) {
	tests := map[syscall.Signal]bool{syscall.SIGTERM: true, syscall.SIGINT: true, syscall.SIGKILL: false}
	for signal, want := range tests {
		t.Run(signal.String(), func(
			t *testing.T,
		) {
			pid := startEcho(t)
			require.NoError(t, syscall.Kill(pid, signal))

			assert.Equal(t, want, endsByItself(pid, testGrace))
		})
	}
}
