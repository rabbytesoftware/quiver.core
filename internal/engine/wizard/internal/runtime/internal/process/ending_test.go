package process

import (
	"bytes"
	"log/slog"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

func TestKill_ItGoesOnAllTheSame_SaysSo(
	t *testing.T,
) {
	for want, running := range map[string]program.Program{
		"permission denied":      refused{},
		"program: still running": stays{},
	} {
		logged := killedAs7(t, running)

		assert.Contains(t, logged, `pid=7 program=app err="process: end 7: `+want+`"`)
	}
}

func killedAs7(
	t *testing.T,
	running program.Program,
) string {
	t.Helper()
	killed := &baseProcess{cmd: exec.CommandContext(t.Context(), "app"), open: func(
		domainRuntime.Process,
	) program.Program {
		return running
	}}
	killed.current.PID = 7
	logged, before := &bytes.Buffer{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	defer slog.SetDefault(before)

	killed.kill(t.Context())
	return logged.String()
}

type stays struct {
	program.Program
}
