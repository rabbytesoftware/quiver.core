package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func processOf(
	pid int,
) Process {
	return Process{Family: Family{ProcessID: ProcessID{PID: pid, Birth: "1"}}}
}

func TestProcesses_With_KeepsEveryProgramOnce(
	t *testing.T,
) {
	first := Processes{processOf(1)}
	windowed := processOf(1)
	windowed.HasInterface = true

	assert.Equal(t, Processes{processOf(1), processOf(2)}, first.With(processOf(2)))
	assert.Equal(t, Processes{windowed}, first.With(windowed))
	assert.Equal(t, Processes{processOf(1)}, first)
	assert.Equal(t, first, first.With())
	assert.Nil(t, Processes(nil).With())
}
