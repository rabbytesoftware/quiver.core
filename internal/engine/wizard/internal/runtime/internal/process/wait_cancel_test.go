package process

import (
	"context"
	"runtime"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

func longRunning() string {
	if runtime.GOOS == "windows" {
		return "ping -n 60 127.0.0.1 > nul"
	}
	return "sleep 60"
}

func TestWait_CancelledContextReturnsOnlyOnceTheProcessIsGone(
	t *testing.T,
) {
	config := models.NewConfig([]string{longRunning()})
	config.ShellWrap = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	proc, err := newProcess(ctx, config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}
	pid := proc.PID()

	cancel()
	if err := proc.Wait(ctx); err != context.Canceled {
		t.Fatalf("Wait() error = %v, want context.Canceled", err)
	}

	select {
	case <-proc.Done():
	default:
		t.Fatal("Wait() returned while the process was still running")
	}
	if isAlive(pid) {
		t.Fatalf("process %d still alive after Wait() returned", pid)
	}
}
