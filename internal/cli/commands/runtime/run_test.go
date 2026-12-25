package runtime_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

func TestRun_OfAnArrowWithoutAnApp_SaysWhyAndWhich(
	t *testing.T,
) {
	const refusal = `{"success":false,"error":"the arrow installed no app that could be started","code":"no_app","namespace":"` + testNS + `"}`
	open := make(chan struct{})
	t.Cleanup(func() { close(open) })
	daemon := (&fakeDaemon{t: t, wsHold: open}).handler()
	refusing := http.NewServeMux()
	refusing.HandleFunc(http.MethodPost+" /", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(refusal))
	})
	refusing.Handle("/", daemon)
	srv := httptest.NewServer(refusing)
	t.Cleanup(srv.Close)

	_, err := runRuntime(t, newSession(t, srv.URL, false), "json", nil, "run", testNS)

	refused, isRefused := errors.AsType[*client.APIError](err)
	require.True(t, isRefused, "got %v", err)
	assert.Equal(t, &client.APIError{
		Status:    http.StatusUnprocessableEntity,
		Code:      "no_app",
		Message:   "the arrow installed no app that could be started",
		Namespace: testNS,
	}, refused)
	assert.EqualError(t, refused, "the arrow installed no app that could be started ("+testNS+")")
}
