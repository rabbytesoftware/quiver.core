//go:build linux

package proclist

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	bootLine    = "cpu 1 2\nbtime 1700000000\nprocesses 9\n"
	statTail    = " 1 1 1 0 -1 4194560 1 0 0 0 0 0 0 0 20 0 1 0 250 0 0"
	runningStat = "7 (a (odd) name) S" + statTail
)

func table(
	t *testing.T,
	boot string,
	stat string,
) linux {
	t.Helper()
	folder := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "7"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "8"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "bus"), 0o700))
	require.NoError(t, os.Symlink("/opt/app/app", filepath.Join(folder, "7", "exe")))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "7", "stat"), []byte(stat), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "stat"), []byte(boot), 0o600))
	return linux{table: os.DirFS(folder)}
}

func TestLinux_List_ReadsTheTable(
	t *testing.T,
) {
	started := time.Unix(1700000002, 500_000_000).UTC()
	testCases := []struct {
		name string
		stat string
		want []Entry
	}{
		{"running", runningStat, []Entry{{PID: 7, StartedAt: started, Path: "/opt/app/app"}}},
		{"ended and not collected", "7 (a) Z" + statTail, []Entry{}},
		{"cut short", "7 (a) S 1", []Entry{}},
		{"start isn't a number", "7 (a) S 1 1 1 0 -1 1 1 0 0 0 0 0 0 0 20 0 1 0 soon 0", []Entry{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			got, err := table(t, bootLine, tc.stat).List(t.Context())

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestLinux_BootTimeUnknown_Fails(
	t *testing.T,
) {
	list := table(t, "cpu 1 2\n", runningStat)

	_, err := list.List(t.Context())
	require.ErrorContains(t, err, "boot time")
	_, err = list.StartedAt(7)
	require.ErrorContains(t, err, "boot time")

	_, err = linux{table: os.DirFS(filepath.Join(t.TempDir(), "missing"))}.List(t.Context())
	require.ErrorContains(t, err, "proclist: list")
	_, err = linux{table: os.DirFS(t.TempDir())}.List(t.Context())
	require.ErrorContains(t, err, "boot time")
}

func TestLinux_SameStart_ForgivesTheRoundedBootTime(
	t *testing.T,
) {
	at := time.Unix(1700000002, 0)

	assert.True(t, linux{}.SameStart(at, at.Add(time.Second)))
	assert.True(t, linux{}.SameStart(at.Add(time.Second), at))
	assert.False(t, linux{}.SameStart(at, at.Add(1500*time.Millisecond)))
}

func TestLinux_Mark_StaysTheSameWhenTheClockIsSet(
	t *testing.T,
) {
	before, err := table(t, bootLine, runningStat).Mark(7)
	require.NoError(t, err)

	after, err := table(t, "btime 1800000000\n", runningStat).Mark(7)

	require.NoError(t, err)
	assert.Equal(t, int64(250), before)
	assert.Equal(t, before, after)
}
