package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLineFor_IsWhatTheShellRuns(
	t *testing.T,
) {
	tests := map[string]string{
		`sh -c "a && b" name`:          "a && b",
		`bash -lc a`:                   "a",
		`bash -e -o pipefail -c "a b"`: "a b",
		`sh ./script.sh -c a`:          "",
		`sh /opt/script -c a`:          "",
		`bash --rc`:                    "",
		`sh -c`:                        "",
		`cmd /d /C a "b c"`:            `a "b c"`,
		`cmd /k "a b"`:                 "a b",
		`cmd -c a`:                     "",
		`eval a "b c"`:                 `a "b c"`,
		"eval":                         "",
	}
	for line, want := range tests {
		t.Run(line, func(
			t *testing.T,
		) {
			words := split(line)[0]

			assert.True(t, isShell(words[0].text))
			assert.Equal(t, want, lineFor(words[0].text, words[1:]))
		})
	}
}
