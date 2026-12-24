package command_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
)

func TestLaunched_AreTheWordsThatCouldNameAProgram(
	t *testing.T,
) {
	tests := map[string][]string{
		"cd app && firefox -P work":       {"firefox", "-P", "work"},
		"DISPLAY=:0 firefox;sleep 1":      {"DISPLAY=:0", "firefox", "sleep", "1"},
		`start "" chrome`:                 {"start", "chrome"},
		`"/opt/a browser/run" %u`:         {"/opt/a browser/run", "/opt/a", "browser/run", "%u"},
		`sh -c "cd x && firefox"`:         {"sh", "-c", "cd x && firefox", "firefox"},
		"(firefox > out.log 2>&1) & wait": {"firefox", "out.log", "2", "1", "wait"},
		`"never closed`:                   {"never closed", "never", "closed"},
		" \t ":                            nil,
		"cd firefox && ./start.sh":        {"./start.sh"},
		"pkill -f firefox; ./app":         {"./app"},
		"killall firefox":                 nil,
		"/usr/bin/pkill firefox":          nil,
		"TASKKILL.EXE /IM firefox.exe":    nil,
		`pkill "x; firefox"`:              nil,
		"./app --browser firefox run":     {"./app", "run"},
		"./app --browser=firefox run":     {"./app", "run"},
		"./app --browser; firefox":        {"./app", "firefox"},
		"env -- firefox --new-window":     {"env", "firefox"},
		"flatpak run --branch=x org.b.B":  {"flatpak", "run", "org.b.B"},
	}
	for line, want := range tests {
		t.Run(line, func(
			t *testing.T,
		) {
			assert.Equal(t, want, command.Launched(line))
		})
	}
}
