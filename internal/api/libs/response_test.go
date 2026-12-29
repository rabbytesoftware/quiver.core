package libs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

type envelope struct {
	Success   bool    `json:"success"`
	Error     *string `json:"error"`
	Namespace string  `json:"namespace"`
	Data      any     `json:"data"`
}

func newContext(method, path string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, nil)
	return c, w
}

func TestWriteMutationOK(t *testing.T) {
	c, w := newContext(http.MethodPost, "/")
	libs.WriteMutationOK(c, http.StatusCreated, "github.com/user/repo")

	assert.Equal(t, http.StatusCreated, w.Code)
	var env envelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.True(t, env.Success)
	assert.Nil(t, env.Error)
	assert.Equal(t, "github.com/user/repo", env.Namespace)
}

func TestWriteMutationResult(t *testing.T) {
	c, w := newContext(http.MethodPatch, "/")
	libs.WriteMutationResult(c, http.StatusOK, "github.com/user/repo", map[string]string{"key": "val"})

	assert.Equal(t, http.StatusOK, w.Code)
	var env envelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.True(t, env.Success)
	assert.Nil(t, env.Error)
	assert.Equal(t, "github.com/user/repo", env.Namespace)
	assert.Equal(t, map[string]any{"key": "val"}, env.Data)
}

func TestWriteQueryOK(t *testing.T) {
	c, w := newContext(http.MethodGet, "/")
	libs.WriteQueryOK(c, map[string]string{"key": "val"})

	assert.Equal(t, http.StatusOK, w.Code)
	var env map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.True(t, env["success"].(bool))
	_, hasErr := env["error"]
	assert.True(t, hasErr, "error key must always be present in the envelope")
	assert.Nil(t, env["error"])
	assert.NotNil(t, env["data"])
}

func TestWriteQueryWithStatus_Success(t *testing.T) {
	c, w := newContext(http.MethodGet, "/")
	libs.WriteQueryWithStatus(c, http.StatusOK, map[string]string{"key": "val"})

	assert.Equal(t, http.StatusOK, w.Code)
	var env map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.True(t, env["success"].(bool))
	assert.NotNil(t, env["data"])
}

func TestWriteQueryWithStatus_Failure(t *testing.T) {
	c, w := newContext(http.MethodGet, "/")
	libs.WriteQueryWithStatus(c, http.StatusUnprocessableEntity, map[string]string{"valid": "false"})

	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	var env map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.False(t, env["success"].(bool))
	assert.NotNil(t, env["data"])
}

func TestWriteErr(t *testing.T) {
	c, w := newContext(http.MethodPost, "/")
	libs.WriteErr(c, http.StatusNotFound, "not found", "github.com/user/repo")

	assert.Equal(t, http.StatusNotFound, w.Code)
	var env envelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.False(t, env.Success)
	require.NotNil(t, env.Error)
	assert.Equal(t, "not found", *env.Error)
	assert.Equal(t, "github.com/user/repo", env.Namespace)
}

func TestWriteErr_NoNamespace(t *testing.T) {
	c, w := newContext(http.MethodGet, "/")
	libs.WriteErr(c, http.StatusInternalServerError, "internal error", "")

	var env map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	_, hasNs := env["namespace"]
	assert.False(t, hasNs, "namespace should be omitted when empty")
}

func TestWriteFailure_WritesCodeDetailAndNamespace(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		err    error
		ns     string
		status int
		want   string
	}{
		{
			"with the arrows it is about",
			fmt.Errorf("remove: %w", apperrors.NewAffectedArrows(
				apperrors.ErrDependentsExist, []domain.Namespace{"github.com/acme/site@stable"},
			)),
			"",
			http.StatusUnprocessableEntity,
			"error",
		},
		{
			"without a detail",
			fmt.Errorf("get: %w", apperrors.ErrNotFound),
			"github.com/acme/site@stable",
			http.StatusNotFound,
			"error_without_detail",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c, w := newContext(http.MethodGet, "/")

			libs.WriteFailure(c, tc.err, tc.ns)

			example, err := os.ReadFile("../v0/dto/testdata/contract/" + tc.want + ".json")
			require.NoError(t, err)
			assert.Equal(t, tc.status, w.Code)
			assert.JSONEq(t, string(example), w.Body.String())
		})
	}
}

func TestWriteFailure_APortThatIsTaken_IsNamedInTheDetail(
	t *testing.T,
) {
	c, w := newContext(http.MethodPost, "/")

	libs.WriteFailure(c, fmt.Errorf("begin execution: %w", apperrors.NewPortTaken("GAME_PORT", 25565)), "")

	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.JSONEq(
		t,
		`{"success":false,"error":"port 25565 is already in use","code":"port_taken","detail":{"name":"GAME_PORT","port":25565}}`,
		w.Body.String(),
	)
}

func TestWriteErr_HasNoCode(
	t *testing.T,
) {
	c, w := newContext(http.MethodPost, "/")

	libs.WriteErr(c, http.StatusBadRequest, "body must be a json object with a q field", "")

	example, err := os.ReadFile("../v0/dto/testdata/contract/error_without_code.json")
	require.NoError(t, err)
	assert.JSONEq(t, string(example), w.Body.String())
}

func TestWriteUnauthorized(
	t *testing.T,
) {
	logged := captureLogs(t)
	c, w := newContext(http.MethodGet, "/")

	libs.WriteUnauthorized(c, "missing or malformed bearer token")

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.JSONEq(
		t, `{"success":false,"error":"missing or malformed bearer token","code":"unauthorized"}`, w.Body.String(),
	)
	assert.Empty(t, logged.String())
}

func captureLogs(
	t *testing.T,
) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	return &buf
}

func TestWriteFailure_LogsOnlyFaults(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
		want []string
	}{
		{"an error nobody named", errors.New("add: something specific"), []string{"something specific", "github.com/u/r", "code=internal"}},
		{"a remote that failed", fmt.Errorf("add: dial: %w", apperrors.ErrFetchFailed), []string{"add: dial", "code=fetch_failed"}},
		{"a request that was wrong", fmt.Errorf("get: %w", apperrors.ErrNotFound), nil},
		{"an arrow without an open window", fmt.Errorf("ui: %w", apperrors.ErrNoSurface), nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logged := captureLogs(t)
			c, _ := newContext(http.MethodGet, "/")

			libs.WriteFailure(c, tc.err, "github.com/u/r")

			assertLogged(t, tc.want, logged.String())
		})
	}
}

func TestWriteFailure_TheClientGaveUp_IsNoFault(
	t *testing.T,
) {
	logged := captureLogs(t)
	c, w := newContext(http.MethodGet, "/")
	gone, giveUp := context.WithCancel(t.Context())
	c.Request = c.Request.WithContext(gone)
	giveUp()

	libs.WriteFailure(c, fmt.Errorf("search: %w", gone.Err()), "github.com/u/r")

	assert.Equal(t, 499, c.Writer.Status())
	assert.Empty(t, w.Body.String())
	assert.Empty(t, logged.String())
}

func TestWriteFailure_CancelledInsideWhileTheClientWaits_IsAFault(
	t *testing.T,
) {
	logged := captureLogs(t)
	c, w := newContext(http.MethodGet, "/")

	libs.WriteFailure(c, fmt.Errorf("search: %w", context.Canceled), "github.com/u/r")

	assert.Equal(t, http.StatusInternalServerError, c.Writer.Status())
	assert.JSONEq(
		t, `{"success":false,"error":"internal error","code":"internal","namespace":"github.com/u/r"}`, w.Body.String(),
	)
	assertLogged(t, []string{"level=ERROR", "search: context canceled", "code=internal"}, logged.String())
}

func assertLogged(
	t *testing.T,
	want []string,
	logged string,
) {
	t.Helper()
	for _, text := range want {
		assert.Contains(t, logged, text)
	}
	assert.Equal(t, len(want) == 0, logged == "")
}
