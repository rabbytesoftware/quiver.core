package command_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
)

func TestFirst_IsTheProgramOfTheLine(
	t *testing.T,
) {
	tests := map[string][2]string{
		"firefox":                          {"firefox", ""},
		"  /usr/bin/firefox %u":            {"/usr/bin/firefox", "%u"},
		`"C:\Program Files\b.exe" -x "%1"`: {`C:\Program Files\b.exe`, ` -x "%1"`},
		`"never closed`:                    {"never closed", ""},
		"":                                 {"", ""},
	}
	for line, want := range tests {
		t.Run(line, func(
			t *testing.T,
		) {
			word, rest := command.First(line)

			assert.Equal(t, want, [2]string{word, rest})
		})
	}
}

func TestProgram_FollowsLinksToTheFile(
	t *testing.T,
) {
	self, err := os.Executable()
	require.NoError(t, err)
	self, err = filepath.EvalSymlinks(self)
	require.NoError(t, err)

	found, isFound := command.Program(self)
	assert.True(t, isFound)
	assert.Equal(t, self, found)

	for _, word := range []string{"", "./server", "no-such-program-anywhere", filepath.Join(t.TempDir(), "missing")} {
		_, isFound := command.Program(word)
		assert.False(t, isFound, word)
	}
}
