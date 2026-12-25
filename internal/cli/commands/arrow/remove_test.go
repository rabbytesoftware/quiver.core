package arrow_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runner"
)

func TestArrowRemove_SaysWhatIsStillInstalled(
	t *testing.T,
) {
	const refusal = "still installed, uninstall first: github.com/user/app@stable"
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, err := w.Write([]byte(`{"success":false,"code":"arrow_installed","error":"` + refusal + `"}`))
		assert.NoError(t, err)
	}))
	t.Cleanup(daemon.Close)
	root := arrow.New(newSession(t, daemon.URL), runner.New(&runner.Flags{})).Cmd()
	root.SetArgs([]string{"remove", testNS, "--yes"})

	err := root.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), refusal)
}
