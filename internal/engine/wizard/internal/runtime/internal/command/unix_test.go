//go:build darwin || linux

package command_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
)

func TestLaunched_TheWayAUnixShellWritesThem(
	t *testing.T,
) {
	t.Setenv("QUIVER_WORDS_BROWSER", "/opt/browser/browser")

	assert.Equal(t, []string{"/opt/browser/browser"}, command.Launched("$QUIVER_WORDS_BROWSER 'x'"))
	assert.Equal(t, []string{"/opt/browser/browser"}, command.Launched(`"${QUIVER_WORDS_BROWSER}"`))
	assert.Equal(t, []string{"/opt/a browser"}, command.Launched(`/opt/a\ browser`))
}

func TestLaunched_CommentsAndDocuments_LaunchNothing(
	t *testing.T,
) {
	tests := map[string][]string{
		"./app # opens in (firefox)":                  {"./app"},
		"# firefox\n./app":                            {"./app"},
		"./app; # it's firefox\nfirefox":              {"./app", "firefox"},
		"echo a#b; firefox":                           {"echo", "firefox"},
		"echo '# x'; firefox":                         {"echo", "firefox"},
		"echo \\# x; firefox":                         {"echo", "firefox"},
		"cat <<END > page\nfirefox\nEND\n./app":       {"cat", "./app"},
		"cat << 'E D'\nfirefox\nE D\n./app":           {"cat", "./app"},
		"cat <<-END; ./app\n\tfirefox\n\tEND\nchrome": {"cat", "./app", "chrome"},
		"cat <<- END\n\ta\n\tEND\nfirefox":            {"cat", "firefox"},
		"cat << -END\nfirefox\n-END\n./app":           {"cat", "./app"},
		"cat <<'-END'\nfirefox\n-END\n./app":          {"cat", "./app"},
		"n=$((1<<3))\nfirefox":                        {"1", "firefox"},
		"echo $((x<<2)); true\nfirefox":               {"echo", "x", "true", "firefox"},
		"((n<<=1))\nfirefox":                          {"n", "firefox"},
		"cat $((1<<3)) <<END\nfirefox\nEND\n./app":    {"cat", "1", "./app"},
		"cat <<A <<B\nfirefox\nA\nfirefox\nB\n./app":  {"cat", "./app"},
		"cat <<< firefox; ./app":                      {"cat", "./app"},
		"cat < firefox; ./app":                        {"cat", "./app"},
		"cat <<END\nfirefox":                          {"cat"},
	}
	for line, want := range tests {
		t.Run(line, func(
			t *testing.T,
		) {
			assert.Equal(t, want, command.Launched(line))
		})
	}
}
