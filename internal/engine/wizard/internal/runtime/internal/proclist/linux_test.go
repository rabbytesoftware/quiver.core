//go:build linux

package proclist

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	thisBoot    = "0d2f5a1c-boot"
	statTail    = " 1 5 1 0 -1 4194560 1 0 0 0 0 0 0 0 20 0 1 0 250 0 0"
	runningStat = "7 (a (odd) name) S" + statTail
)

var seven = domainRuntime.ProcessID{PID: 7, Birth: thisBoot + "/250"}

func table(
	t *testing.T,
	boot string,
	stat string,
) linux {
	t.Helper()
	folder := t.TempDir()
	fill(t, folder, boot, stat)
	return linux{table: os.DirFS(folder)}
}

func fill(
	t *testing.T,
	folder string,
	boot string,
	stat string,
) {
	t.Helper()
	bootFolder := filepath.Join(folder, filepath.Dir(bootFile))
	require.NoError(t, os.MkdirAll(bootFolder, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "7"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "8"), 0o700))
	require.NoError(t, os.Symlink("/opt/app/app", filepath.Join(folder, "7", "exe")))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "7", "stat"), []byte(stat), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(folder, statFile), []byte("cpu 1 2\nbtime 1000\nprocesses 9\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(folder, bootFile), []byte(boot+"\n"), 0o600))
}

func beginNumbers(
	t *testing.T,
	folder string,
	at string,
) {
	t.Helper()
	require.NoError(t, os.Mkdir(filepath.Join(folder, "1"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "1", statFile), []byte(strings.Replace(runningStat, "250", at, 1)), 0o600))
}

func TestLinux_List_ReadsTheTable(
	t *testing.T,
) {
	entry := Entry{ProcessID: seven, Parent: 1, Name: "a (odd) name", StartedAt: time.Unix(2, 500_000_000), Path: "/opt/app/app"}
	tests := map[string]struct {
		stat string
		want []Entry
	}{
		"running":                 {runningStat, []Entry{entry}},
		"ended and not collected": {"7 (a) Z" + statTail, []Entry{}},
		"cut short":               {"7 (a) S 1", []Entry{}},
		"start isn't a number":    {strings.Replace(runningStat, "250", "soon", 1), []Entry{}},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			got, err := table(t, thisBoot, tc.stat).List(t.Context())

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestLinux_IsRunning_KnowsItsOwnStartOfTheMachine(
	t *testing.T,
) {
	assert.True(t, table(t, thisBoot, runningStat).IsRunning(seven))
	assert.False(t, table(t, "after a restart", runningStat).IsRunning(seven))
	assert.False(t, table(t, thisBoot, strings.Replace(runningStat, "250", "251", 1)).IsRunning(seven))

	ended := table(t, thisBoot, "7 (a) Z"+statTail)
	assert.False(t, ended.IsRunning(seven))
	same, err := ended.Identify(7)
	require.NoError(t, err)
	assert.Equal(t, seven, same)
}

func TestLinux_Family_IsTheGroup(
	t *testing.T,
) {
	list := table(t, thisBoot, runningStat)

	stranger := domainRuntime.ProcessID{PID: 7, Birth: "another"}
	for name, tc := range map[string]struct {
		group int
		known domainRuntime.ProcessID
		want  []domainRuntime.ProcessID
	}{
		"a known one is in it":           {5, seven, []domainRuntime.ProcessID{seven}},
		"the known one is in another":    {6, seven, []domainRuntime.ProcessID{seven}},
		"no group was recorded":          {0, seven, []domainRuntime.ProcessID{seven}},
		"another program has the number": {5, stranger, []domainRuntime.ProcessID{}},
	} {
		members, err := list.Family(domainRuntime.Process{Family: domainRuntime.Family{Group: tc.group}}, []domainRuntime.ProcessID{tc.known})

		require.NoError(t, err)
		assert.Equal(t, tc.want, members, name)
	}
}

func TestLinux_NoTable_SaysSo(
	t *testing.T,
) {
	list := linux{table: os.DirFS(t.TempDir())}

	_, err := list.List(t.Context())
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = list.Identify(7)
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = list.Family(domainRuntime.Process{Family: domainRuntime.Family{Group: 5}}, nil)
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.False(t, list.IsRunning(seven))
	assert.Empty(t, list.Describe([]domainRuntime.ProcessID{seven}))
}

func TestLinux_Describe_AlsoWhoseProgramCannotBeRead(
	t *testing.T,
) {
	folder := t.TempDir()
	fill(t, folder, thisBoot, runningStat)
	list := linux{table: os.DirFS(folder)}
	stranger := domainRuntime.ProcessID{PID: 7, Birth: "another"}
	want := Entry{ProcessID: seven, Parent: 1, Name: "a (odd) name", StartedAt: time.Unix(2, 500_000_000), Path: "/opt/app/app"}

	assert.Equal(t, []Entry{want}, list.Describe([]domainRuntime.ProcessID{seven, stranger, {PID: 8}}))

	require.NoError(t, os.Remove(filepath.Join(folder, "7", "exe")))
	want.Path = ""
	assert.Equal(t, []Entry{want}, list.Describe([]domainRuntime.ProcessID{seven}))
}

func TestLinux_BeganAt_OnlyWhatIsGoneIsNotRunning(
	t *testing.T,
) {
	tests := map[string]struct {
		pid    int
		stat   string
		want   time.Time
		isGone bool
	}{
		"running":                 {7, runningStat, time.Unix(1002, 500_000_000), false},
		"ended and not collected": {7, "7 (a) Z" + statTail, time.Time{}, true},
		"no such process":         {9, runningStat, time.Time{}, true},
		"cut short":               {7, "7 (a) S 1", time.Time{}, false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			began, err := table(t, thisBoot, tc.stat).BeganAt(tc.pid)

			assert.Equal(t, tc.want, began)
			assert.Equal(t, tc.want.IsZero(), err != nil)
			assert.Equal(t, tc.isGone, errors.Is(err, ErrNotRunning))
		})
	}
}

func TestLinux_BeganAt_NobodyKnowsWhenTheMachineStarted_SaysSo(
	t *testing.T,
) {
	folder := t.TempDir()
	fill(t, folder, thisBoot, runningStat)
	list := linux{table: os.DirFS(folder)}

	require.NoError(t, os.WriteFile(filepath.Join(folder, statFile), []byte("cpu 1 2\n"), 0o600))
	_, err := list.BeganAt(7)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNotRunning)
	_, err = list.TakenSince(7)
	require.Error(t, err)

	require.NoError(t, os.Remove(filepath.Join(folder, statFile)))
	_, err = list.BeganAt(7)
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.NotErrorIs(t, err, ErrNotRunning)
}

func TestLinux_TakenSince_IsWhenNumbersBeganToBeGiven(
	t *testing.T,
) {
	folder := t.TempDir()
	fill(t, folder, thisBoot, runningStat)
	list := linux{table: os.DirFS(folder)}

	since, err := list.TakenSince(7)
	require.NoError(t, err)
	assert.Equal(t, time.Unix(1000, 0), since, "the first process can't be read")

	beginNumbers(t, folder, "90000")
	since, err = list.TakenSince(7)
	require.NoError(t, err)
	assert.Equal(t, time.Unix(1900, 0), since, "a container began later than its machine")
}

func TestLinux_Successors_AreInItsGroupAndBeganAfterIt(
	t *testing.T,
) {
	folder := t.TempDir()
	fill(t, folder, thisBoot, runningStat)
	beginNumbers(t, folder, "2")
	list := linux{table: os.DirFS(folder)}
	before, after := domainRuntime.ProcessID{PID: 6, Birth: thisBoot + "/200"}, domainRuntime.ProcessID{PID: 6, Birth: thisBoot + "/300"}
	tests := map[string]struct {
		process domainRuntime.ProcessID
		group   int
		want    []domainRuntime.ProcessID
	}{
		"it began after it":        {before, 5, []domainRuntime.ProcessID{seven}},
		"it began before it":       {after, 5, []domainRuntime.ProcessID{}},
		"another start":            {domainRuntime.ProcessID{PID: 6, Birth: "another/200"}, 5, nil},
		"nobody knows when it was": {domainRuntime.ProcessID{PID: 6}, 5, nil},
		"another group":            {before, 4, []domainRuntime.ProcessID{}},
		"no group was recorded":    {before, 0, nil},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			got, err := list.Successors(domainRuntime.Process{Family: domainRuntime.Family{ProcessID: tc.process, Group: tc.group}})

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestLinux_Successors_CountFromTheFirstOfTheRunAndFromProcessOne(
	t *testing.T,
) {
	const earlier, later = thisBoot + "/200", thisBoot + "/300"
	tests := map[string]struct {
		began   string
		process domainRuntime.Family
		want    []domainRuntime.ProcessID
	}{
		"older than the recorded one, younger than the first": {
			"100",
			domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 9, Birth: later}, First: domainRuntime.ProcessID{PID: 5, Birth: earlier}, Group: 5},
			[]domainRuntime.ProcessID{seven},
		},
		"the container was started again since": {
			"220", domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 5, Birth: earlier}, Group: 5}, nil,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			fill(t, folder, thisBoot, runningStat)
			beginNumbers(t, folder, tc.began)

			got, err := linux{table: os.DirFS(folder)}.Successors(domainRuntime.Process{Family: tc.process})

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestLinux_Successors_NobodyKnowsSinceWhenNumbersAreGiven_TakesNobodyUp(
	t *testing.T,
) {
	process := domainRuntime.Process{Family: domainRuntime.Family{
		ProcessID: domainRuntime.ProcessID{PID: 6, Birth: thisBoot + "/200"}, Group: 5,
	}}
	for name, list := range map[string]linux{
		"process 1 is hidden": table(t, thisBoot, runningStat),
		"there is no table":   {table: os.DirFS(t.TempDir())},
	} {
		later, err := list.Successors(process)

		require.ErrorContains(t, err, "proclist: since when numbers are given", name)
		assert.Empty(t, later, name)
	}
}
