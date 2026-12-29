//go:build windows

package process

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

const consoleHost = "conhost.exe"

func unmovedButForItsConsole(
	t *testing.T,
) (Open, func(
	process domainRuntime.Process,
),
) {
	t.Helper()
	list := &watchedList{Proclist: proclist.New(), t: t, rows: map[int]watchedRow{}}
	openWatched := func(
		process domainRuntime.Process,
	) program.Program {
		return program.New(list, ticked, process)
	}
	return openWatched, func(
		process domainRuntime.Process,
	) {
		row := list.rowOf(process.PID)
		isItsConsole := strings.EqualFold(row.name, consoleHost) && row.parent == process.FirstOne().PID
		assert.True(t, isItsConsole, "the program went on as %d, %q below %d", process.PID, row.name, row.parent)
	}
}
