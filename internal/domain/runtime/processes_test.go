package runtime

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

func TestProcesses_ReadsARowThatHeldOne(
	t *testing.T,
) {
	one, err := json.Marshal(processOf(1))
	require.NoError(t, err)
	many, err := json.Marshal(Processes{processOf(1), processOf(2)})
	require.NoError(t, err)
	tests := map[string]struct {
		data string
		want Processes
	}{
		"one":     {string(one), Processes{processOf(1)}},
		"many":    {string(many), Processes{processOf(1), processOf(2)}},
		"none":    {"null", nil},
		"another": {" " + string(one), Processes{processOf(1)}},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			row := ArrowRuntime{}

			require.NoError(t, json.Unmarshal([]byte(`{"Unended":`+tc.data+`}`), &row))

			assert.Equal(t, tc.want, row.Unended)
		})
	}
	assert.Error(t, json.Unmarshal([]byte(`{"PID":"no"}`), &Processes{}))
}
