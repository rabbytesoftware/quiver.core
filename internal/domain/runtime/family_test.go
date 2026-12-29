package runtime

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFamily_FirstOne_IsTheOneThatRunsUntilAnotherCarriesOn(
	t *testing.T,
) {
	first, next := ProcessID{PID: 71, Birth: "1"}, ProcessID{PID: 72, Birth: "2"}

	assert.Equal(t, first, Family{ProcessID: first}.FirstOne())
	assert.Equal(t, first, Family{ProcessID: next, First: first}.FirstOne())
}

func TestFamily_IsSavedBesideTheRestOfItsRun(
	t *testing.T,
) {
	const saved = `{"pid":72,"birth":"2","group":71,"first":{"pid":71,"birth":"1"}`
	family := Family{
		ProcessID: ProcessID{PID: 72, Birth: "2"},
		Group:     71,
		First:     ProcessID{PID: 71, Birth: "1"},
	}
	var process Process
	var run Execution

	require.NoError(t, json.Unmarshal([]byte(saved+`,"hasInterface":true}`), &process))
	require.NoError(t, json.Unmarshal([]byte(saved+`,"id":"one"}`), &run))
	assert.Equal(t, Process{Family: family, HasInterface: true}, process)
	assert.Equal(t, Execution{ID: "one", Family: family}, run)

	raw, err := json.Marshal(Process{Family: family})
	require.NoError(t, err)
	assert.JSONEq(t, saved+"}", string(raw))
}
