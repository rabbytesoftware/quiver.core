package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWrapper_Launched_IsWhatStandsBehindItsOwnOptions(
	t *testing.T,
) {
	tests := map[string][]word{
		"env -u HOME A=1 app":              {{text: "A=1"}, {text: "app"}},
		"env -- app --flag":                {{text: "app"}, {text: "--flag"}},
		"nice -n 5 app":                    {{text: "app"}},
		"timeout -s KILL 10 app":           {{text: "app"}},
		"timeout 10":                       {},
		"command app":                      {{text: "app"}},
		"command -v app":                   nil,
		"sudo --list app":                  nil,
		"flatpak run --branch=x org.b.B":   {{text: "org.b.B"}},
		"flatpak install org.b.B":          nil,
		"flatpak":                          nil,
		`start "a title" /b /D "C:/x" app`: {{text: "app"}},
		"start app":                        {{text: "app"}},
		"start":                            {},
	}
	for line, want := range tests {
		t.Run(line, func(
			t *testing.T,
		) {
			words := split(line)[0]

			assert.ElementsMatch(t, want, wrappers()[words[0].text].launched(words[1:]))
		})
	}
}
