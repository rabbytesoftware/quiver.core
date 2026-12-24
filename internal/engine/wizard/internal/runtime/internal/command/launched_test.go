package command_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
)

func TestLaunched_AreThePrograms(
	t *testing.T,
) {
	tests := map[string][]string{
		"cd app && firefox -P work":                               {"cd", "firefox"},
		"DISPLAY=:0 firefox;sleep 1":                              {"firefox", "sleep"},
		"DISPLAY=:0":                                              nil,
		`start "" chrome`:                                         {"start", "chrome"},
		`"/opt/a browser/run" %u`:                                 {"/opt/a browser/run"},
		`sh -c "cd x && firefox"`:                                 {"sh", "cd", "firefox"},
		`cmd.exe /c start "" chrome.exe`:                          {"cmd.exe", "start", "chrome.exe"},
		"(firefox > out.log) & wait":                              {"firefox", "wait"},
		`"never closed`:                                           {"never closed"},
		" \t ":                                                    nil,
		"cd firefox && ./start.sh":                                {"cd", "./start.sh"},
		`MOZ_X="1" env A="a b" firefox`:                           {"env", "firefox"},
		"sudo -Eu bob firefox":                                    {"sudo", "firefox"},
		"timeout -k5s 10 firefox":                                 {"timeout", "firefox"},
		"env -C/opt/menu firefox":                                 {"env", "firefox"},
		"sudo -ualexg firefox":                                    {"sudo", "firefox"},
		`powershell -ep bypass -c "Start-Process chrome"`:         {"powershell", "Start-Process", "chrome"},
		"powershell -w hidden Start-Process chrome":               {"powershell", "Start-Process", "chrome"},
		"systemd-run -P firefox":                                  {"systemd-run", "firefox"},
		"powershell -ExecutionPolicy Bypass Start-Process chrome": {"powershell", "Start-Process", "chrome"},
		`pwsh -c "Start-Process -FilePath chrome"`:                {"pwsh", "Start-Process", "chrome"},
		"echo firefox":                                            {"echo"},
		"which firefox":                                           {"which"},
		"command -v firefox || exit 1; ./app":                     {"command", "exit", "./app"},
		"rm -rf chrome":                                           {"rm"},
		"pkill -f firefox; ./app":                                 {"pkill", "./app"},
		`pkill "x; firefox"`:                                      {"pkill"},
		"./app --browser firefox run":                             {"./app"},
		"setsid --wait firefox":                                   {"setsid", "firefox"},
		"nohup env A=1 nice -n 5 firefox x":                       {"nohup", "env", "nice", "firefox"},
		"flatpak run --branch=x org.b.B":                          {"flatpak", "org.b.B"},
		"if test -f x; then firefox; fi":                          {"if", "test", "then", "firefox", "fi"},
	}
	for line, want := range tests {
		t.Run(line, func(
			t *testing.T,
		) {
			assert.Equal(t, want, command.Launched(line))
		})
	}
}
