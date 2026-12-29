//go:build darwin || linux

package signal

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

func newTestSetup(t *testing.T) (*handler, runtime.Runtime) {
	t.Helper()
	rt, err := runtime.New()
	require.NoError(t, err)
	return NewHandler().(*handler), rt
}

func testNSKey() string {
	return "test/user/repo/arrow"
}

func startProcess(t *testing.T, rt runtime.Runtime, command string) runtime.Process {
	t.Helper()
	config := runtime.NewConfig([]string{command})
	config.ShellWrap = true
	proc, err := rt.Start(context.Background(), config)
	require.NoError(t, err)
	return proc
}

func takeProgram(
	t *testing.T,
	rt runtime.Runtime,
	proc runtime.Process,
) runtime.Program {
	t.Helper()
	program, err := rt.Take(context.Background(), proc.PID(), proc.StartedAt())
	require.NoError(t, err)
	return program
}

func TestHandler_Execute_Success(t *testing.T) {
	h, rt := newTestSetup(t)

	proc := startProcess(t, rt, "sleep 10")
	defer proc.Kill(context.Background())

	sig := domainstep.NewSignalStep("stop", domainstep.SignalKindGraceful, "5s", true)
	err := h.Execute(context.Background(), wizstep.Request{NSKey: testNSKey(), Program: takeProgram(t, rt, proc)}, sig)

	assert.NoError(t, err)
}

func TestHandler_Execute_NoProcess(t *testing.T) {
	h, _ := newTestSetup(t)

	sig := domainstep.NewSignalStep("stop", domainstep.SignalKindGraceful, "5s", true)
	err := h.Execute(context.Background(), wizstep.Request{NSKey: testNSKey()}, sig)

	assert.ErrorIs(t, err, ErrNoProcess)
}

func TestHandler_Execute_InvalidSignal(t *testing.T) {
	h, rt := newTestSetup(t)

	proc := startProcess(t, rt, "sleep 10")
	defer proc.Kill(context.Background())

	sig := domainstep.NewSignalStep("bad", domainstep.SignalKind("invalid"), "5s", true)
	err := h.Execute(context.Background(), wizstep.Request{NSKey: testNSKey(), Program: takeProgram(t, rt, proc)}, sig)

	assert.ErrorIs(t, err, ErrInvalidSignal)
}

func TestHandler_Execute_InvalidTimeout_ReturnsError(t *testing.T) {
	h, rt := newTestSetup(t)

	proc := startProcess(t, rt, "sleep 10")
	defer proc.Kill(context.Background())

	sig := domainstep.NewSignalStep("stop", domainstep.SignalKindGraceful, "not-a-duration", true)
	err := h.Execute(context.Background(), wizstep.Request{NSKey: testNSKey(), Program: takeProgram(t, rt, proc)}, sig)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid timeout")
}
