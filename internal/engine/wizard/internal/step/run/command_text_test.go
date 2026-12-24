package run

import (
	"os"
	"os/exec"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

const (
	show = "printf '[%s]' "
	mark = "${github.com/acme/library.MARK}"
)

func requestOn(
	target domain.OS,
) wizstep.Request {
	return wizstep.Request{OSArch: target, Vars: map[string]string{
		"FOLDER": "/quiver", "REF": "v1;reboot", "github.com/acme/library.MARK": "x;reboot",
	}}
}

func TestTextOf_WhatIsBuilt(
	t *testing.T,
) {
	const command = `echo "${FOLDER}/${REF}" ${HOME} ` + mark
	const written = `echo "/quiver/${REF}" ${HOME} `
	kept := []string{"REF", "github.com/acme/library.MARK"}
	carried := map[string]string{"REF": "${REF}", "QUIVER_TEXT_1": mark}
	testCases := []struct {
		name   string
		target domain.OS
		kept   []string
		want   commandText
	}{
		{"every value is filled in", domain.OSLinuxAMD64, nil, commandText{`echo "/quiver/v1;reboot" ${HOME} x;reboot`, map[string]string{}}},
		{"names stay on linux", domain.OSLinuxAMD64, kept, commandText{written + "${QUIVER_TEXT_1}", carried}},
		{"names stay on macos", domain.OSDarwinARM64, kept, commandText{written + "${QUIVER_TEXT_1}", carried}},
		{"names stay on windows", domain.OSWindowsAMD64, kept, commandText{written + mark, nil}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := requestOn(tc.target)

			got := textOf(req, domainstep.NewRunStep("remove", command, false, "", true).LeavingAsWritten(tc.kept))

			assert.Equal(t, tc.want, got)
			assert.Equal(t, requestOn(tc.target), req)
		})
	}
}

func ranWith(
	t *testing.T,
	text commandText,
) string {
	t.Helper()
	command := exec.CommandContext(t.Context(), "sh", "-c", text.command)
	command.Env = append(os.Environ(), "REF=of-the-shell", "OTHER=of-the-shell")
	for name, value := range text.env {
		command.Env = append(command.Env, name+"="+value)
	}
	out, err := command.CombinedOutput()
	require.NoError(t, err, "%s: %s", text.command, out)
	return string(out)
}

func TestTextOf_WhatTheProgramSees(
	t *testing.T,
) {
	if runtime.GOOS == "windows" {
		t.Skip("there is no sh")
	}
	testCases := []struct {
		name    string
		command string
		want    string
	}{
		{"bare", show + "dir/${REF}", "[dir/${REF}]"},
		{"bare at the start of a word", show + "${REF}/x a", "[${REF}/x][a]"},
		{"in double quotes", show + `"dir/${REF} x"`, "[dir/${REF} x]"},
		{"in single quotes", show + "'dir/${REF} x'", "[dir/${REF} x]"},
		{"in each of them", show + `${REF}"${REF}"'${REF}'`, "[${REF}${REF}${REF}]"},
		{"escaped", show + `\${REF} "\${REF}"`, "[${REF}][${REF}]"},
		{"a value that is plain beside it", show + "${FOLDER}/${REF}", "[/quiver/${REF}]"},
		{"in a command inside", show + `$(printf %s ${REF}) "$(printf %s "${REF}")"`, "[${REF}][${REF}]"},
		{"in backticks", show + "`printf %s ${REF}` \"`printf %s ${REF}`\"", "[${REF}][${REF}]"},
		{"in a document", "cat <<END\nit's ${REF} \"x\"\nEND\n" + show + "${REF}", "it's ${REF} \"x\"\n[${REF}]"},
		{"in a quoted document", "cat <<'END'\nit's ${REF}\nEND\n" + show + "${REF}", "it's ${REF}\n[${REF}]"},
		{"after a shift", show + "$((1<<2))\n" + show + "'${REF}'", "[4][${REF}]"},
		{"in a second shell", "sh -c \"" + `printf '[%s]' dir/${REF}` + "\"", "[dir/${REF}]"},
		{"in single quotes for a second shell", `sh -c 'printf "[%s]" "dir/${REF}"'`, "[dir/${REF}]"},
		{"a port without a number", show + "${GAME_PORT}", "[${GAME_PORT}]"},
		{"something else when it is there", show + "${REF:+x}", "[x]"},
		{"without its end", show + "${REF%.*}", "[${REF}]"},
		{"a value of another arrow", show + mark + ` "dir/` + mark + `"`, "[" + mark + "][dir/" + mark + "]"},
		{"a value of another arrow in a second shell", `sh -c 'printf "[%s]" "` + mark + `"'`, "[" + mark + "]"},
		{"a name of the shell", show + "${OTHER}", "[of-the-shell]"},
	}
	kept := []string{"REF", "GAME_PORT", "github.com/acme/library.MARK"}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			step := domainstep.NewRunStep("remove", tc.command, false, "", true).LeavingAsWritten(kept)

			text := textOf(requestOn(domain.OSLinuxAMD64), step)

			assert.Equal(t, tc.want, ranWith(t, text))
			assert.NotContains(t, text.command, "reboot")
		})
	}
}
