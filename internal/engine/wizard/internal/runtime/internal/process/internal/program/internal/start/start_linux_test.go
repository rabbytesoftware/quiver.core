package start

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	fakePID     = 4242
	fakeBoot    = "e4343c21-abb9-4b6f-a388-2546dddbbf45"
	anotherBoot = "00000000-abb9-4b6f-a388-2546dddbbf45"
)

type fakeSystem struct {
	boot         string
	uptime       time.Duration
	startedAfter time.Duration
}

func (s fakeSystem) startOfProgram(
	t *testing.T,
) string {
	t.Helper()
	const ticksPerSecond = 100
	fields := strings.Fields(strings.Repeat("0 ", 52))
	fields[0], fields[1], fields[2] = fmt.Sprint(fakePID), "(app)", "S"
	fields[21] = fmt.Sprint(int(s.startedAfter.Seconds() * ticksPerSecond))

	proc := t.TempDir()
	writeFake(t, proc, "stat", "btime 1\n")
	writeFake(t, proc, "uptime", fmt.Sprintf("%.2f 0.00\n", s.uptime.Seconds()))
	writeFake(t, proc, "sys/kernel/random/boot_id", s.boot+"\n")
	writeFake(t, proc, fmt.Sprintf("%d/stat", fakePID), strings.Join(fields, " "))
	t.Setenv("HOST_PROC", proc)

	starts, err := Of(context.Background(), []int32{fakePID})
	require.NoError(t, err)
	return starts[fakePID]
}

func writeFake(
	t *testing.T,
	dir string,
	name string,
	content string,
) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestOf_ComparedWithASavedStart(
	t *testing.T,
) {
	saved := fakeSystem{boot: fakeBoot, uptime: time.Hour, startedAfter: 50 * time.Minute}
	testCases := []struct {
		name string
		seen fakeSystem
		want bool
	}{
		{
			name: "the same program is recognised",
			seen: saved,
			want: true,
		},
		{
			name: "a clock set a day ahead changes nothing",
			seen: fakeSystem{boot: fakeBoot, uptime: time.Hour - 24*time.Hour, startedAfter: 50 * time.Minute},
			want: true,
		},
		{
			name: "a clock set a day back changes nothing",
			seen: fakeSystem{boot: fakeBoot, uptime: time.Hour + 24*time.Hour, startedAfter: 50 * time.Minute},
			want: true,
		},
		{
			name: "a program started later with the same pid is a stranger",
			seen: fakeSystem{boot: fakeBoot, uptime: time.Hour, startedAfter: 51 * time.Minute},
		},
		{
			name: "the same second of another boot is a stranger",
			seen: fakeSystem{boot: anotherBoot, uptime: time.Hour, startedAfter: 50 * time.Minute},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsSame(saved.startOfProgram(t), tc.seen.startOfProgram(t)))
		})
	}
}

func TestOf_WithoutABootID_IsAnError(
	t *testing.T,
) {
	t.Setenv("HOST_PROC", t.TempDir())

	_, err := Of(context.Background(), []int32{fakePID})

	assert.ErrorIs(t, err, errNoBootID)
}

func TestIsSame_UnreadableStarts_AreNeverTheSame(
	t *testing.T,
) {
	for _, start := range []string{"", fakeBoot, fakeBoot + "/", fakeBoot + "/soon"} {
		assert.False(t, IsSame(start, start), start)
	}
}
