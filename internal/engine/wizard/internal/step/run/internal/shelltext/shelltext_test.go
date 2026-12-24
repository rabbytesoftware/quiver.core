package shelltext_test

import (
	"os"
	"os/exec"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/run/internal/shelltext"
)

const (
	show = "printf '[%s]' "
	mark = "${github.com/acme/library.MARK}"
)

func ranWith(
	t *testing.T,
	text shelltext.Text,
) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("there is no sh")
	}
	command := exec.CommandContext(t.Context(), "sh", "-c", text.Command)
	command.Env = append(os.Environ(), "REF=of-the-shell", "OTHER=of-the-shell")
	for name, value := range text.Env {
		command.Env = append(command.Env, name+"="+value)
	}
	out, err := command.CombinedOutput()
	require.NoError(t, err, "%s: %s", text.Command, out)
	return string(out)
}

func TestFill_TheProgramSeesTheNameAsItWasWritten(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		command string
		want    string
	}{
		{"bare", show + "dir/${REF}", "[dir/${REF}]"},
		{"bare at the end of a word", show + "${REF}/x a", "[${REF}/x][a]"},
		{"in double quotes", show + `"dir/${REF} x"`, "[dir/${REF} x]"},
		{"in single quotes", show + "'dir/${REF} x'", "[dir/${REF} x]"},
		{"in each of them", show + `${REF}"${REF}"'${REF}'`, "[${REF}${REF}${REF}]"},
		{"double quotes in single ones", show + `'"${REF}"'`, `["${REF}"]`},
		{"a single quote in double ones", show + `"it's ${REF}"`, "[it's ${REF}]"},
		{"after an escaped quote", show + `\'${REF}\"${REF}`, `['${REF}"${REF}]`},
		{"an escaped quote in double ones", show + `"\"${REF}"`, `["${REF}]`},
		{"already escaped", show + `\${REF} "\${REF}"`, "[${REF}][${REF}]"},
		{"an escaped backslash before it", show + `\\${REF}`, `[\${REF}]`},
		{"a value of another arrow", show + mark + ` "` + mark + `" '` + mark + `'`, "[" + mark + "][" + mark + "][" + mark + "]"},
		{"a name of the shell", show + "${OTHER}", "[${OTHER}]"},
		{"a default with a command", show + "${REF:-$(echo x y)}", "[${REF:-$(echo x y)}]"},
		{"a value that is plain beside it", show + `${FOLDER}/${REF}`, "[/quiver/${REF}]"},
		{"in a command inside", show + `$(printf %s ${REF}) "$(printf %s "${REF}")"`, "[${REF}][${REF}]"},
		{"in backticks", show + "`printf %s ${REF}` \"`printf %s ${REF}`\"", "[${REF}][${REF}]"},
		{"in quotes in backticks", show + "`printf %s \"${REF}\"``printf %s '${REF}'`", "[${REF}${REF}]"},
		{"in brackets", "(" + show + "${REF})", "[${REF}]"},
		{"after a comment with a quote", "# it's a comment ${REF}\n" + show + "${REF}", "[${REF}]"},
		{"a hash in a word", show + "a#'${REF}'", "[a#${REF}]"},
		{"in a document", "cat <<END\nit's ${REF} \"x\"\nEND\n" + show + "${REF}", "it's ${REF} \"x\"\n[${REF}]"},
		{"in a quoted document", "cat <<'END'\nit's ${REF}\nEND\n" + show + "${REF}", "it's ${REF}\n[${REF}]"},
		{"in an indented document after a comment", "cat <<-END # it's\n\t${REF}\n\tEND\n" + show + "'${REF}'", "${REF}\n[${REF}]"},
		{"in two documents", "cat <<A; cat <<'B'\n${REF}\nA\n'${REF}\nB\n" + show + "${REF}", "${REF}\n'${REF}\n[${REF}]"},
		{"after a comment behind a bracket", "(true)# it's\n" + show + "${REF}", "[${REF}]"},
		{"a hash behind a command inside", show + "$(printf x)#'${REF}'", "[x#${REF}]"},
		{"a hash behind an escaped space", show + `a\ #'${REF}'`, "[a #${REF}]"},
		{"a comment on a line that goes on", "true \\\n# it's\n" + show + "${REF}", "[${REF}]"},
		{"in a document with an indented end", "cat <<END\n\tEND\n'${REF}'\nEND\n" + show + "${REF}", "\tEND\n'${REF}'\n[${REF}]"},
		{"in a document with a line that goes on", "cat <<END\nx\\\nEND\n'${REF}'\nEND\n", "xEND\n'${REF}'\n"},
		{"after a shift", show + "$((1<<(1+1)))\n" + show + "'${REF}'", "[4][${REF}]"},
		{"in brackets in a command inside", show + "$( (printf %s '${REF}'); printf x)", "[${REF}x]"},
		{"in brackets in brackets", "((" + show + "'${REF}'); printf x)", "[${REF}]x"},
		{"in single quotes for a second shell", `sh -c 'printf "[%s]" "${REF}"'`, "[${REF}]"},
		{"another name for a second shell", "sh -c \"" + `printf '[%s]' dir/${DATA_DIR}` + "\"", "[dir/${DATA_DIR}]"},
		{"another name in single quotes for a second shell", `sh -c 'printf "[%s]" "dir/${DATA_DIR}"'`, "[dir/${DATA_DIR}]"},
		{"a default for a second shell", `sh -c 'printf "[%s]" "${EMPTY:-/}"'`, "[${EMPTY:-/}]"},
		{"a default with a command and quotes", show + `"${DIR:-$(dirname "${0}")}"`, `[${DIR:-$(dirname "${0}")}]`},
		{"a default with a name", show + `"${DATA:-"${HOME}/x y"}/app"`, `[${DATA:-"${HOME}/x y"}/app]`},
		{"a default with a name for a second shell", `sh -c 'printf "[%s]" "${DATA:-${HOME}/share}/app"'`, "[${DATA:-${HOME}/share}/app]"},
		{"in escaped quotes in backticks in quotes", show + "\"`printf %s \\\"${REF:-a  b}\\\"`\"", "[${REF:-a  b}]"},
		{"after a document whose end has a space", "cat <<'END OF'\n${REF}\nEND OF\n" + show + "'${REF}'", "${REF}\n[${REF}]"},
		{"behind a dollar", show + `"$${REF}" $${REF}`, "[$${REF}][$${REF}]"},
		{"in a second shell", "sh -c \"" + `printf '[%s]' dir/${REF}` + "\"", "[dir/${REF}]"},
	}
	kept := []string{"REF", "OTHER", "DATA_DIR", "EMPTY:-/", "REF:-$(echo x y)", "github.com/acme/library.MARK"}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			text := shelltext.Fill(tc.command, map[string]string{"FOLDER": "/quiver", "REF": "v1;reboot"}, kept)

			assert.Equal(t, tc.want, ranWith(t, text))
			assert.NotContains(t, text.Command, "reboot")
		})
	}
}

func TestFill_WhatIsBuilt(
	t *testing.T,
) {
	vars := map[string]string{"FOLDER": "/quiver", "REF": "v1;reboot"}
	testCases := []struct {
		name    string
		command string
		want    shelltext.Text
	}{
		{"nothing to keep", "rm ${FOLDER}/x", shelltext.Text{Command: "rm /quiver/x", Env: map[string]string{}}},
		{"a value behind a backslash", `rm \${FOLDER}`, shelltext.Text{Command: `rm \/quiver`, Env: map[string]string{}}},
		{"a name that is not closed", "rm ${REF", shelltext.Text{Command: "rm ${REF", Env: map[string]string{}}},
		{"a quote that is not closed", "rm 'x ${REF}", shelltext.Text{Command: "rm 'x ${REF}", Env: map[string]string{"REF": "${REF}"}}},
		{"a backslash at the end", `rm x\`, shelltext.Text{Command: `rm x\`, Env: map[string]string{}}},
		{"a document that is not named", "cat <<", shelltext.Text{Command: "cat <<", Env: map[string]string{}}},
		{"a text for a program", "cat <<<${REF}", shelltext.Text{
			Command: `cat <<<"${QUIVER_TEXT_0}"`, Env: map[string]string{"REF": "${REF}", "QUIVER_TEXT_0": "${REF}"},
		}},
		{"behind the number of the process", "echo $$${OTHER}", shelltext.Text{
			Command: `echo $$"${QUIVER_TEXT_0}"`, Env: map[string]string{"OTHER": "${OTHER}", "QUIVER_TEXT_0": "${OTHER}"},
		}},
		{"a name without a value", "rm ${OTHER}", shelltext.Text{
			Command: `rm "${QUIVER_TEXT_0}"`, Env: map[string]string{"OTHER": "${OTHER}", "QUIVER_TEXT_0": "${OTHER}"},
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, shelltext.Fill(tc.command, vars, []string{"REF"}))
		})
	}
}
