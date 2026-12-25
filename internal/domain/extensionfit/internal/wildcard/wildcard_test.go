package wildcard_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit/internal/wildcard"
)

func TestWildcard(
	t *testing.T,
) {
	const (
		fetch = "https://github.com/*/*/releases/download/*/*.crowbar-ext"
		run   = "${PARENT_PATH}/crowbar ext install ./*.crowbar-ext"
		drop  = "crowbar ext uninstall *"
	)
	testCases := []struct {
		name    string
		text    string
		written string
		want    bool
	}{
		{name: "the same text", text: "crowbar sync", written: "crowbar sync", want: true},
		{name: "a download", text: fetch, written: "https://github.com/acme/crowbar-jira/releases/download/v1.2.0/jira.crowbar-ext", want: true},
		{name: "a name to fill in", text: fetch, written: "https://github.com/acme/crowbar-jira/releases/download/${REF}/jira.crowbar-ext", want: true},
		{name: "a name inside a piece", text: fetch, written: "https://github.com/acme/crowbar-jira/releases/download/v${REF}-rc/jira-${REF}.crowbar-ext", want: true},
		{name: "names one after another", text: drop, written: "crowbar ext uninstall ${REF}${PORT}", want: true},
		{name: "a command", text: run, written: "${PARENT_PATH}/crowbar ext install ./jira.crowbar-ext", want: true},
		{name: "every letter a piece may hold", text: drop, written: "crowbar ext uninstall _aZ9.x-y+z@1:2=3", want: true},
		{name: "a dot at the end", text: drop, written: "crowbar ext uninstall jira.", want: true},
		{name: "the ending twice", text: run, written: "${PARENT_PATH}/crowbar ext install ./a.crowbar-ext.crowbar-ext", want: true},
		{name: "letters of an expression stand for themselves", text: "echo (a|b)+ .", written: "echo (a|b)+ .", want: true},
		{name: "a dot stands for a dot", text: "crowbar.exe", written: "crowbar-exe"},
		{name: "another case", text: "crowbar sync", written: "Crowbar sync"},
		{name: "only the start fits", text: "crowbar sync", written: "crowbar sync now"},
		{name: "only the end fits", text: "crowbar sync", written: "sudo crowbar sync"},
		{name: "a line before", text: "crowbar sync", written: "id\ncrowbar sync"},
		{name: "a second line", text: "crowbar sync", written: "crowbar sync\nid"},
		{name: "a line end", text: "crowbar sync", written: "crowbar sync\n"},
		{name: "a second line after a piece", text: drop, written: "crowbar ext uninstall jira\nid"},
		{name: "a line end after a piece", text: drop, written: "crowbar ext uninstall jira\n"},
		{name: "a second command", text: drop, written: "crowbar ext uninstall jira;id"},
		{name: "a command after an and", text: drop, written: "crowbar ext uninstall jira&&id"},
		{name: "a pipe", text: drop, written: "crowbar ext uninstall jira|sh"},
		{name: "a command inside", text: drop, written: "crowbar ext uninstall $(id)"},
		{name: "a command in backticks", text: drop, written: "crowbar ext uninstall `id`"},
		{name: "a name of the shell", text: drop, written: "crowbar ext uninstall $HOME"},
		{name: "a redirect", text: drop, written: "crowbar ext uninstall jira>x"},
		{name: "quotes", text: drop, written: `crowbar ext uninstall "jira"`},
		{name: "a backslash", text: drop, written: `crowbar ext uninstall a\b`},
		{name: "a home folder", text: drop, written: "crowbar ext uninstall ~root"},
		{name: "two words", text: drop, written: "crowbar ext uninstall jira linear"},
		{name: "a tab", text: drop, written: "crowbar ext uninstall jira\tlinear"},
		{name: "an option", text: drop, written: "crowbar ext uninstall --all"},
		{name: "a short option", text: drop, written: "crowbar ext uninstall -a"},
		{name: "a folder", text: drop, written: "crowbar ext uninstall a/b"},
		{name: "the folder above", text: drop, written: "crowbar ext uninstall .."},
		{name: "two dots inside", text: drop, written: "crowbar ext uninstall a..b"},
		{name: "two dots at the end", text: drop, written: "crowbar ext uninstall a.."},
		{name: "a file that is hidden", text: drop, written: "crowbar ext uninstall .jira"},
		{name: "a piece is never empty", text: drop, written: "crowbar ext uninstall "},
		{name: "a piece is never missing", text: fetch, written: "https://github.com/acme/crowbar-jira/releases/download/v1/.crowbar-ext"},
		{name: "a folder more than the text has", text: fetch, written: "https://github.com/acme/crowbar-jira/releases/download/v1/x/jira.crowbar-ext"},
		{name: "a query", text: fetch, written: "https://github.com/acme/crowbar-jira/releases/download/v1/x?y.crowbar-ext"},
		{name: "an escaped slash", text: fetch, written: "https://github.com/acme/crowbar-jira/releases/download/v1/x%2Fy.crowbar-ext"},
		{name: "a letter outside the alphabet", text: drop, written: "crowbar ext uninstall jirá"},
		{name: "a name Quiver does not fill in", text: drop, written: "crowbar ext uninstall ${TOKEN}"},
		{name: "a value of another arrow", text: drop, written: "crowbar ext uninstall ${github.com/acme/tool.BIN}"},
		{name: "a default of the shell", text: drop, written: "crowbar ext uninstall ${REF:-$(id)}"},
		{name: "a name that is not closed", text: drop, written: "crowbar ext uninstall ${REF"},
		{name: "a text that is no text", text: "crowbar \xff", written: "crowbar \xff"},
		{name: "a star in the command stands for nothing", text: drop, written: "crowbar ext uninstall *"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, wildcard.Wildcard(tc.text, tc.written, []string{"REF", "PORT"}))
		})
	}
}

func TestWildcard_NoNames_TakesInLettersOnly(
	t *testing.T,
) {
	assert.True(t, wildcard.Wildcard("add *", "add jira", nil))
	assert.False(t, wildcard.Wildcard("add *", "add ${REF}", nil))
}
