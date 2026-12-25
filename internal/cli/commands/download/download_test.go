package download_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runner"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/session"
	"github.com/rabbytesoftware/quiver.core/internal/cli/config"
)

type daemon struct {
	answer string
	status int
	asked  []string
}

func (d *daemon) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	body, _ := io.ReadAll(r.Body)
	d.asked = append(d.asked, r.Method+" "+r.URL.Path+string(body))
	w.WriteHeader(d.status)
	_, _ = io.WriteString(w, d.answer)
}

func run(
	t *testing.T,
	d *daemon,
	output string,
	args ...string,
) (string, error) {
	t.Helper()
	server := httptest.NewServer(d)
	t.Cleanup(server.Close)
	path := filepath.Join(t.TempDir(), "cli.yaml")
	cfg, err := config.Load(path)
	require.NoError(t, err)
	require.NoError(t, cfg.Add(config.Context{Name: "test", Server: server.URL}, true))
	sess := session.New(session.Deps{IsTTYFunc: func() bool { return false }}, &session.Flags{Config: path})
	cmd := download.New(sess, runner.New(&runner.Flags{Output: output})).Cmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetArgs(args)
	err = cmd.ExecuteContext(t.Context())
	return out.String(), err
}

func TestCmd_HasEveryCommandOfTheQueue(
	t *testing.T,
) {
	names := []string{}
	for _, cmd := range download.New(nil, nil).Cmd().Commands() {
		names = append(names, cmd.Name())
	}

	assert.ElementsMatch(t, []string{"list", "pause", "resume", "now", "cancel"}, names)
}

func decoded(
	t *testing.T,
	raw string,
) (value map[string]any) {
	t.Helper()
	require.NoError(t, json.Unmarshal([]byte(raw), &value), raw)
	return value
}
