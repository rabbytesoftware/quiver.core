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
	const saved = `{"pid":72,"birth":"2","group":71,"first":{"pid":71,"birth":"1"},"own":["/opt/app"],"isBrowser":true`
	family := Family{
		ProcessID: ProcessID{PID: 72, Birth: "2"},
		Group:     71,
		First:     ProcessID{PID: 71, Birth: "1"},
		Own:       []string{"/opt/app"},
		IsBrowser: true,
	}
	var process Process
	var run Execution

	require.NoError(t, json.Unmarshal([]byte(saved+`,"hasInterface":true}`), &process))
	require.NoError(t, json.Unmarshal([]byte(saved+`,"id":"one"}`), &run))
	assert.Equal(t, Process{Family: family, HasInterface: true}, process)
	assert.Equal(t, Execution{ID: "one", Family: family}, run)

	family.Spared = []ProcessID{{PID: 80, Birth: "3"}}
	raw, err := json.Marshal(Process{Family: family})
	require.NoError(t, err)
	assert.JSONEq(t, saved+`,"spared":[{"pid":80,"birth":"3"}]}`, string(raw))
}

func TestKnown_EveryProcessThatIsNamedOnce(
	t *testing.T,
) {
	first, now, theirs := ProcessID{PID: 1, Birth: "a"}, ProcessID{PID: 2, Birth: "b"}, ProcessID{PID: 3, Birth: "c"}
	tests := map[string]struct {
		family Family
		want   []ProcessID
	}{
		"nobody":             {Family{ProcessID: ProcessID{PID: 7}}, []ProcessID{}},
		"one":                {Family{ProcessID: first}, []ProcessID{first}},
		"another carries on": {Family{ProcessID: now, First: first, Spared: []ProcessID{theirs}}, []ProcessID{first, now, theirs}},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, tc.family.Known())
		})
	}
}
