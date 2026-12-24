package runtime_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/clierr"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runner"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runtime"
)

type printingDaemon struct {
	status int
	answer string
	frames []string
	asked  []string
	cut    bool
}

func (d *printingDaemon) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	d.asked = append(d.asked, r.URL.RequestURI())
	if r.Header.Get("Upgrade") == "" || d.status != 0 {
		w.WriteHeader(max(d.status, http.StatusOK))
		_, _ = w.Write([]byte(d.answer))
		return
	}
	up := websocket.Upgrader{}
	conn, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	for _, frame := range d.frames {
		_ = conn.WriteMessage(websocket.TextMessage, []byte(frame))
	}
	if !d.cut {
		_, _, _ = conn.ReadMessage()
	}
}

func (d *printingDaemon) run(
	t *testing.T,
	format string,
	args ...string,
) (string, error) {
	t.Helper()
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	return runRuntime(t, newSession(t, srv.URL, false), format, nil, append([]string{"output"}, args...)...)
}

const printedAnswer = `{"success":true,"data":{` +
	`"method":"execute","execution_id":"run-1","text":"one\ntwo\n","truncated":true,"running":false}}`

func TestOutput_PrintsTheTextAsItIs(
	t *testing.T,
) {
	d := &printingDaemon{answer: printedAnswer}

	out, err := d.run(t, "table", testNS)

	require.NoError(t, err)
	assert.Equal(t, "one\ntwo\n", out)
	assert.Equal(t, []string{"/v0/runtime/github.com%2Fuser%2Fapp/output?method=execute"}, d.asked)
}

func TestOutput_Json_HasTheRunToo(
	t *testing.T,
) {
	d := &printingDaemon{answer: printedAnswer}

	out, err := d.run(t, "json", testNS, "--method", "backup")

	require.NoError(t, err)
	assert.JSONEq(t, `{"method":"execute","execution_id":"run-1","text":"one\ntwo\n","truncated":true,"running":false}`, out)
	assert.Equal(t, []string{"/v0/runtime/github.com%2Fuser%2Fapp/output?method=backup"}, d.asked)
}

func TestOutput_Follow_PrintsUntilTheMethodEnds(
	t *testing.T,
) {
	const (
		one   = `{"event":"output","method":"execute","execution_id":"run-1","text":"one\n"}`
		two   = `{"event":"output","method":"execute","execution_id":"run-1","text":"two\n"}`
		ended = `{"event":"ended","method":"execute","execution_id":"run-1"}`
	)
	tests := map[string]struct {
		format string
		want   string
	}{
		"text": {"table", "one\ntwo\n"},
		"json": {"json", one + "\n" + two + "\n" + ended + "\n"},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			d := &printingDaemon{frames: []string{one, two, ended}}

			out, err := d.run(t, tc.format, testNS, "--follow")

			require.NoError(t, err)
			assert.Equal(t, tc.want, out)
		})
	}
}

func TestOutput_FollowIsCutOff_Fails(
	t *testing.T,
) {
	d := &printingDaemon{frames: []string{`{"event":"output","text":"one"}`}, cut: true}

	_, err := d.run(t, "table", testNS, "--follow")

	require.EqualError(t, err, "the connection ended before the output did; run it again")
}

func TestOutput_CannotBeShown_SaysWhy(
	t *testing.T,
) {
	refused := &printingDaemon{
		status: http.StatusNotFound,
		answer: `{"success":false,"error":"method has no output","code":"output_not_found"}`,
	}
	tests := map[string]struct {
		format string
		args   []string
		code   int
		text   string
	}{
		"never ran":              {"table", []string{testNS}, client.ExitFailed, "method has no output"},
		"never ran, as json":     {"json", []string{testNS}, client.ExitFailed, "method has no output"},
		"never ran, followed":    {"table", []string{testNS, "-f"}, client.ExitFailed, "method has no output"},
		"not an arrow":           {"table", []string{"nope"}, client.ExitUsage, "invalid namespace"},
		"no such format":         {"xml", []string{testNS}, client.ExitUsage, "unknown output format"},
		"yaml can't be followed": {"yaml", []string{testNS, "-f"}, client.ExitUsage, "--follow writes text or json"},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			_, err := refused.run(t, tc.format, tc.args...)

			require.ErrorContains(t, err, tc.text)
			assert.Equal(t, tc.code, clierr.ExitCode(err))
		})
	}
}

type brokenPipe struct{}

func (brokenPipe) Write(
	[]byte,
) (int, error) {
	return 0, assert.AnError
}

func TestOutput_CannotBePrinted_Fails(
	t *testing.T,
) {
	for _, args := range [][]string{{"output", testNS}, {"output", testNS, "-f"}} {
		srv := httptest.NewServer(&printingDaemon{answer: printedAnswer, frames: []string{`{"event":"output","text":"one"}`}})
		root := &cobra.Command{Use: "quiver", SilenceUsage: true, SilenceErrors: true}
		root.AddCommand(runtime.New(newSession(t, srv.URL, false), runner.New(&runner.Flags{Output: "table"})).Cmd()...)
		root.SetOut(brokenPipe{})
		root.SetArgs(args)

		require.ErrorIs(t, root.Execute(), assert.AnError)

		srv.Close()
	}
}

func TestOutput_NoDaemon_IsUnreachable(
	t *testing.T,
) {
	for _, args := range [][]string{{testNS}, {testNS, "-f"}} {
		_, err := runRuntime(t, newSession(t, "tcp://127.0.0.1:1", false), "table", nil, append([]string{"output"}, args...)...)

		assert.Equal(t, client.ExitConnection, clierr.ExitCode(err))
	}
}
