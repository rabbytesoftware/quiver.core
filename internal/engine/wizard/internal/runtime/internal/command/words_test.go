package command_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
)

func TestWords_AreAllTheShellSees(
	t *testing.T,
) {
	tests := map[string][]string{
		"cd app && firefox -P work":       {"cd", "app", "firefox", "-P", "work"},
		"DISPLAY=:0 firefox;sleep 1":      {"DISPLAY=:0", "firefox", "sleep", "1"},
		`start "" chrome`:                 {"start", "chrome"},
		`"/opt/a browser/run" %u`:         {"/opt/a browser/run", "/opt/a", "browser/run", "%u"},
		`sh -c "cd x && firefox"`:         {"sh", "-c", "cd x && firefox", "cd", "x", "firefox"},
		"(firefox > out.log 2>&1) & wait": {"firefox", "out.log", "2", "1", "wait"},
		`"never closed`:                   {"never closed", "never", "closed"},
		" \t ":                            nil,
	}
	for line, want := range tests {
		t.Run(line, func(
			t *testing.T,
		) {
			assert.Equal(t, want, command.Words(line))
		})
	}
}
