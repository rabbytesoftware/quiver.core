package client_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/cli/testutil"
)

// ─── test server ─────────────────────────────────────────────────────────────

// record captures the last request the fake daemon saw.
type record struct {
	method string
	path   string
	query  string
	body   string
}

func fakeDaemon(t *testing.T, status int, payload string) (*httptest.Server, *record) {
	t.Helper()
	rec := &record{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.method = r.Method
		rec.path = r.URL.EscapedPath()
		rec.query = r.URL.RawQuery
		var buf [4096]byte
		n, _ := r.Body.Read(buf[:])
		rec.body = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(payload))
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

func newClient(t *testing.T, srv *httptest.Server) *client.Client {
	t.Helper()
	c, err := client.New(srv.URL)
	require.NoError(t, err)
	return c
}

// ─── New ─────────────────────────────────────────────────────────────────────

func TestNew_RejectsEmptyServer(t *testing.T) {
	_, err := client.New("")
	assert.Error(t, err)
}

func TestNew_RejectsUnknownScheme(t *testing.T) {
	_, err := client.New("ftp://example.com")
	assert.Error(t, err)
}

func TestNew_AcceptsTCPScheme(t *testing.T) {
	c, err := client.New("tcp://127.0.0.1:40257")
	require.NoError(t, err)
	assert.NotNil(t, c)
}

func TestNew_AcceptsUnixScheme(t *testing.T) {
	c, err := client.New("unix:///tmp/quiver.sock")
	require.NoError(t, err)
	assert.NotNil(t, c)
}

func TestNew_AcceptsNPipeScheme(t *testing.T) {
	c, err := client.New("npipe://quiver")
	require.NoError(t, err)
	assert.NotNil(t, c)
}

// ─── unix socket transport ───────────────────────────────────────────────────

func TestClient_UnixSocketRoundtrip(t *testing.T) {
	sock := filepath.Join(testutil.SocketDir(t), "quiver.sock")
	ln, err := net.Listen("unix", sock)
	require.NoError(t, err)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	c, err := client.New("unix://" + sock)
	require.NoError(t, err)

	err = c.Health(context.Background())
	assert.NoError(t, err)
}

// ─── system ──────────────────────────────────────────────────────────────────

func TestHealth_OK(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK, `{"status":"ok"}`)
	c := newClient(t, srv)

	err := c.Health(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "/v0/health", rec.path)
	assert.Equal(t, http.MethodGet, rec.method)
}

func TestHealth_DaemonDown(t *testing.T) {
	c, err := client.New("tcp://127.0.0.1:1") // nothing listens on port 1
	require.NoError(t, err)

	err = c.Health(context.Background())
	assert.Error(t, err)
	assert.Equal(t, 3, client.ExitCode(err))
}

func TestVersions_ReturnsBuildInfo(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK,
		`{"success":true,"data":{"version":"26.5","build_id":"83","api":{"supported":["v0"],"latest":"v0"}}}`)
	c := newClient(t, srv)

	v, err := c.Versions(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "/versions", rec.path)
	assert.Equal(t, "26.5", v.Version)
	assert.Equal(t, "83", v.BuildID)
	assert.Equal(t, []string{"v0"}, v.API.Supported)
}

// ─── arrows ──────────────────────────────────────────────────────────────────

func TestListArrows_DecodesItems(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK,
		`{"success":true,"data":[{"namespace":"github.com/user/a","name":"A"},{"namespace":"github.com/user/b","name":"B"}]}`)
	c := newClient(t, srv)

	arrows, err := c.ListArrows(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, "/v0/arrow", rec.path)
	require.Len(t, arrows, 2)
	assert.Equal(t, "github.com/user/a", arrows[0].Namespace)
}

func TestListArrows_UserInstalledQuery(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK, `{"success":true,"data":[]}`)
	c := newClient(t, srv)

	all := false
	_, err := c.ListArrows(context.Background(), &all)
	require.NoError(t, err)
	assert.Equal(t, "user_installed=false", rec.query)
}

func TestGetArrow_EncodesNamespace(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK,
		`{"success":true,"data":{"namespace":"github.com/user/a@v1","state":"ready"}}`)
	c := newClient(t, srv)

	detail, err := c.GetArrow(context.Background(), "github.com/user/a@v1")
	require.NoError(t, err)
	assert.Equal(t, "/v0/arrow/github.com%2Fuser%2Fa@v1", rec.path)
	assert.Equal(t, "ready", detail.State)
}

func TestAddArrow_Posts(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusCreated, `{"success":true,"namespace":"github.com/user/a"}`)
	c := newClient(t, srv)

	err := c.AddArrow(context.Background(), "github.com/user/a")
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, rec.method)
	assert.Equal(t, "/v0/arrow/github.com%2Fuser%2Fa", rec.path)
}

func TestRemoveArrow_Deletes(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK, `{"success":true,"namespace":"github.com/user/a"}`)
	c := newClient(t, srv)

	err := c.RemoveArrow(context.Background(), "github.com/user/a")
	require.NoError(t, err)
	assert.Equal(t, http.MethodDelete, rec.method)
}

func TestGetArrowManifest_ReturnsRaw(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK,
		`{"success":true,"data":{"metadata":{"name":"A"}}}`)
	c := newClient(t, srv)

	raw, err := c.GetArrowManifest(context.Background(), "github.com/user/a")
	require.NoError(t, err)
	assert.Equal(t, "/v0/arrow/github.com%2Fuser%2Fa/manifest", rec.path)
	assert.True(t, json.Valid(raw))
	assert.Contains(t, string(raw), `"name":"A"`)
}

func TestSeedArrowManifest_PostsBody(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusCreated, `{"success":true}`)
	c := newClient(t, srv)

	err := c.SeedArrowManifest(context.Background(), "github.com/user/a", []byte("schema: arrow@v0"))
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, rec.method)
	assert.Equal(t, "/v0/arrow/github.com%2Fuser%2Fa/manifest", rec.path)
	assert.Contains(t, rec.body, "schema: arrow@v0")
}

// ─── collections ─────────────────────────────────────────────────────────────

func TestListCollections_DecodesItems(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK,
		`{"success":true,"data":[{"namespace":"github.com/user/col","name":"Col","arrow_count":3,"followed":true}]}`)
	c := newClient(t, srv)

	cols, err := c.ListCollections(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "/v0/collection", rec.path)
	require.Len(t, cols, 1)
	assert.Equal(t, 3, cols[0].ArrowCount)
}

func TestFollowCollection_Posts(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusCreated, `{"success":true}`)
	c := newClient(t, srv)

	err := c.FollowCollection(context.Background(), "github.com/user/col")
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, rec.method)
	assert.Equal(t, "/v0/collection/github.com%2Fuser%2Fcol/follow", rec.path)
}

func TestUnfollowCollection_Deletes(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK, `{"success":true}`)
	c := newClient(t, srv)

	err := c.UnfollowCollection(context.Background(), "github.com/user/col")
	require.NoError(t, err)
	assert.Equal(t, http.MethodDelete, rec.method)
	assert.Equal(t, "/v0/collection/github.com%2Fuser%2Fcol/follow", rec.path)
}

func TestUpdateCollection_PostsManifest(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK, `{"success":true}`)
	c := newClient(t, srv)

	err := c.UpdateCollection(context.Background(), "github.com/user/col")
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, rec.method)
	assert.Equal(t, "/v0/collection/github.com%2Fuser%2Fcol/manifest", rec.path)
}

func TestSeedCollectionManifest_Success_ReturnsNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v0/collection/github.com/u/r/manifest", r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		assert.Equal(t, "name: test\n", string(body))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()

	c, err := client.New(srv.URL)
	require.NoError(t, err)
	assert.NoError(t, c.SeedCollectionManifest(context.Background(), "github.com/u/r", []byte("name: test\n")))
}

func TestGetCollection_DecodesDetail(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK,
		`{"success":true,"data":{"namespace":"github.com/user/col","name":"Col","arrows":[],"maintainers":[],"tags":[],"followed":true}}`)
	c := newClient(t, srv)

	col, err := c.GetCollection(context.Background(), "github.com/user/col")
	require.NoError(t, err)
	assert.Equal(t, "/v0/collection/github.com%2Fuser%2Fcol", rec.path)
	assert.True(t, col.Followed)
}

// ─── runtime ─────────────────────────────────────────────────────────────────

func TestExecuteMethod_PostsVariables(
	t *testing.T,
) {
	srv, rec := fakeDaemon(t, http.StatusAccepted, `{"success":true}`)
	c := newClient(t, srv)

	_, _, err := c.ExecuteMethod(context.Background(), "github.com/user/a", "install", map[string]string{"PORT": "8080"})
	require.NoError(t, err)
	assert.Equal(t, "/v0/runtime/github.com%2Fuser%2Fa/install", rec.path)
	assert.Contains(t, rec.body, `"PORT":"8080"`)
}

func TestExecuteMethod_NoVariablesSendsNoBody(
	t *testing.T,
) {
	srv, rec := fakeDaemon(t, http.StatusAccepted, `{"success":true}`)
	c := newClient(t, srv)

	_, _, err := c.ExecuteMethod(context.Background(), "github.com/user/a", "stop", nil)
	require.NoError(t, err)
	assert.Empty(t, rec.body)
}

func TestRefreshArrow_PatchesManifest(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK, `{"success":true}`)
	c := newClient(t, srv)

	err := c.RefreshArrow(context.Background(), "github.com/user/a")
	require.NoError(t, err)
	assert.Equal(t, http.MethodPatch, rec.method)
	assert.Equal(t, "/v0/arrow/github.com%2Fuser%2Fa", rec.path)
}

func TestExecuteMethod_SaysWhatStarted(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		status  int
		answer  string
		jobID   string
		started bool
	}{
		{"a job", http.StatusAccepted, `{"success":true,"data":{"job_id":"a"}}`, "a", true},
		{"a run without a job", http.StatusAccepted, `{"success":true}`, "", true},
		{"nothing", http.StatusOK, `{"success":true}`, "", false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := fakeDaemon(t, tc.status, tc.answer)

			jobID, started, err := newClient(t, srv).ExecuteMethod(t.Context(), "github.com/user/a", "install", nil)

			require.NoError(t, err)
			assert.Equal(t, tc.jobID, jobID)
			assert.Equal(t, tc.started, started)
		})
	}
}

func TestExecuteMethod_AnAnswerItCannotRead_IsAnError(
	t *testing.T,
) {
	for _, answer := range []string{"not json", `{"success":true,"data":[]}`} {
		t.Run(answer, func(t *testing.T) {
			srv, _ := fakeDaemon(t, http.StatusAccepted, answer)

			_, _, err := newClient(t, srv).ExecuteMethod(t.Context(), "github.com/user/a", "install", nil)

			assert.ErrorContains(t, err, "client: decode")
		})
	}
}

func TestGetRuntime_DecodesSnapshot(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK,
		`{"success":true,"data":{"namespace":"github.com/user/a","state":"running","active_run":{"method":"_execute","pid":42}}}`)
	c := newClient(t, srv)

	rt, err := c.GetRuntime(context.Background(), "github.com/user/a")
	require.NoError(t, err)
	assert.Equal(t, "/v0/runtime/github.com%2Fuser%2Fa", rec.path)
	assert.Equal(t, "running", rt.State)
	require.NotNil(t, rt.ActiveRun)
	assert.Equal(t, 42, rt.ActiveRun.PID)
}

func TestListRuntimes_DecodesSnapshots(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK,
		`{"success":true,"data":[{"namespace":"github.com/user/a","state":"running"},{"namespace":"github.com/user/b","state":"absent"}]}`)
	c := newClient(t, srv)

	rts, err := c.ListRuntimes(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "/v0/runtime", rec.path)
	require.Len(t, rts, 2)
	assert.Equal(t, "absent", rts[1].State)
}

// ─── error mapping ───────────────────────────────────────────────────────────

func TestAPIError_NotFoundCarriesMessage(
	t *testing.T,
) {
	srv, _ := fakeDaemon(t, http.StatusNotFound,
		`{"success":false,"error":"not found","code":"not_found","namespace":"github.com/user/a"}`)
	c := newClient(t, srv)

	_, err := c.GetArrow(context.Background(), "github.com/user/a")
	require.Error(t, err)

	var apiErr *client.APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, http.StatusNotFound, apiErr.Status)
	assert.Equal(t, "not found", apiErr.Message)
	assert.Equal(t, "not_found", apiErr.Code)
	assert.Equal(t, "github.com/user/a", apiErr.Namespace)
	assert.Equal(t, 1, client.ExitCode(err))
}

func TestAPIError_NonJSONBodyStillErrors(t *testing.T) {
	srv, _ := fakeDaemon(t, http.StatusInternalServerError, `boom`)
	c := newClient(t, srv)

	err := c.Health(context.Background())
	require.Error(t, err)
	assert.Equal(t, 1, client.ExitCode(err))
}

func TestExitCode_PlainErrorDefaultsToOne(t *testing.T) {
	assert.Equal(t, 1, client.ExitCode(errors.New("anything")))
}

func TestExitCode_NilIsZero(t *testing.T) {
	assert.Equal(t, 0, client.ExitCode(nil))
}

func TestEnvelope_SuccessFalseWithOKStatusErrors(
	t *testing.T,
) {
	srv, _ := fakeDaemon(t, http.StatusOK, `{"success":false,"error":"drifted","code":"internal"}`)
	c := newClient(t, srv)

	_, err := c.ListArrows(context.Background(), nil)
	var apiErr *client.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusOK, apiErr.Status)
	assert.Equal(t, "drifted", apiErr.Message)
	assert.Equal(t, "internal", apiErr.Code)
}

// ─── coverage: remaining branches ───────────────────────────────────────────

func TestNew_InvalidURIErrors(t *testing.T) {
	_, err := client.New("tcp://bad\x7f uri")
	assert.Error(t, err)
}

func TestNew_UnixHostFormIsAccepted(t *testing.T) {
	testutil.RequireUnix(t)

	// url.Parse of unix://name.sock puts "name.sock" in Host, not Path.
	sock := filepath.Join(testutil.SocketDir(t), "q.sock")
	ln, err := net.Listen("unix", sock)
	require.NoError(t, err)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	// Force the host form: unix://<first-segment>/<rest>
	c, err := client.New("unix://" + strings.TrimPrefix(sock, "/"))
	require.NoError(t, err)
	assert.NoError(t, c.Health(context.Background()))
}

func TestHealth_UnhealthyStatusErrors(t *testing.T) {
	srv, _ := fakeDaemon(t, http.StatusOK, `{"status":"degraded"}`)
	c := newClient(t, srv)

	err := c.Health(context.Background())
	require.Error(t, err)
	assert.Equal(t, 1, client.ExitCode(err))
}

func TestHealth_ErrorStatusRaw(t *testing.T) {
	srv, _ := fakeDaemon(t, http.StatusServiceUnavailable, `down`)
	c := newClient(t, srv)

	err := c.Health(context.Background())
	require.Error(t, err)
	var apiErr *client.APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.Status)
}

func TestHealth_MalformedBodyErrors(t *testing.T) {
	srv, _ := fakeDaemon(t, http.StatusOK, `not-json`)
	c := newClient(t, srv)

	assert.Error(t, c.Health(context.Background()))
}

func TestValidateArrowManifest_PostsBody(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK, `{"success":true,"data":{"valid":true}}`)
	c := newClient(t, srv)

	out, err := c.ValidateArrowManifest(context.Background(), "github.com/user/a", []byte("schema: arrow@v0"))
	require.NoError(t, err)
	assert.Equal(t, "/v0/arrow/github.com%2Fuser%2Fa/manifest/validate", rec.path)
	assert.Contains(t, string(out), `"valid":true`)
}

func TestDo_MalformedDataDecodeErrors(t *testing.T) {
	srv, _ := fakeDaemon(t, http.StatusOK, `{"success":true,"data":"not-an-array"}`)
	c := newClient(t, srv)

	_, err := c.ListArrows(context.Background(), nil)
	assert.Error(t, err)
}

func TestAPIError_ErrorWithoutNamespace(t *testing.T) {
	e := &client.APIError{Status: 500, Message: "kaput"}
	assert.Equal(t, "kaput", e.Error())
}

func TestConnError_ErrorAndUnwrap(t *testing.T) {
	inner := errors.New("refused")
	e := &client.ConnError{Server: "http://x", Err: inner}
	assert.Contains(t, e.Error(), "refused")
	assert.True(t, errors.Is(e, inner))
}

func TestExecuteMethod_DaemonDownIsConnError(
	t *testing.T,
) {
	c, err := client.New("tcp://127.0.0.1:1")
	require.NoError(t, err)

	_, _, err = c.ExecuteMethod(context.Background(), "github.com/user/a", "install", map[string]string{"K": "v"})
	assert.Equal(t, 3, client.ExitCode(err))
}

func TestDo_TruncatedBodyReadErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte(`{"succ`)) // fewer bytes than promised
	}))
	t.Cleanup(srv.CloseClientConnections)
	t.Cleanup(srv.Close)
	c := newClient(t, srv)

	_, err := c.ListArrows(context.Background(), nil)
	assert.Error(t, err)
}

func TestDoRaw_TruncatedBodyReadErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte(`{"st`))
	}))
	t.Cleanup(srv.CloseClientConnections)
	t.Cleanup(srv.Close)
	c := newClient(t, srv)

	assert.Error(t, c.Health(context.Background()))
}

func TestAPIError_ErrorWithNamespace(t *testing.T) {
	e := &client.APIError{Status: 404, Message: "not found", Namespace: "github.com/u/r"}
	assert.Equal(t, "not found (github.com/u/r)", e.Error())
}

// ─── auth ────────────────────────────────────────────────────────────────────

func TestNew_WithToken_SendsBearerHeader(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"data":{"version":"1.0.0","build_id":"abc123","api":{"supported":["v0"],"latest":"v0"}}}`))
	}))
	defer srv.Close()

	c, err := client.New(srv.URL, client.WithToken("abc123"))
	require.NoError(t, err)
	_, err = c.Versions(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "Bearer abc123", gotAuth)
}

func TestNew_NoToken_SendsNoAuthorizationHeader(t *testing.T) {
	var gotAuth string
	sawHeader := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, sawHeader = r.Header.Get("Authorization"), r.Header.Get("Authorization") != ""
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"data":{"version":"1.0.0","build_id":"abc123","api":{"supported":["v0"],"latest":"v0"}}}`))
	}))
	defer srv.Close()

	c, err := client.New(srv.URL)
	require.NoError(t, err)
	_, err = c.Versions(context.Background())
	require.NoError(t, err)
	assert.False(t, sawHeader, "unexpected Authorization header %q", gotAuth)
}

func TestDo_401WithHandler_RetriesOnceWithNewToken(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer fresh" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"error":"missing or malformed bearer token"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"data":{"version":"1.0.0","build_id":"abc123","api":{"supported":["v0"],"latest":"v0"}}}`))
	}))
	defer srv.Close()

	handlerCalls := 0
	c, err := client.New(srv.URL, client.WithUnauthorizedHandler(
		func(_ context.Context, _ *client.Client) (string, error) {
			handlerCalls++
			return "fresh", nil
		},
	))
	require.NoError(t, err)
	_, err = c.Versions(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
	assert.Equal(t, 1, handlerCalls)
}

func TestDo_401HandlerFails_ReturnsConnError(t *testing.T) {
	errPairing := errors.New("pairing failed")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"success":false,"error":"missing or malformed bearer token"}`))
	}))
	defer srv.Close()

	c, err := client.New(srv.URL, client.WithUnauthorizedHandler(
		func(_ context.Context, _ *client.Client) (string, error) {
			return "", errPairing
		},
	))
	require.NoError(t, err)
	_, err = c.Versions(context.Background())
	require.Error(t, err)
	var connErr *client.ConnError
	require.ErrorAs(t, err, &connErr)
	assert.ErrorIs(t, connErr, errPairing)
	assert.Equal(t, client.ExitConnection, client.ExitCode(err))
}

func TestDo_NoHandler_401PassesThroughUnretried(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"success":false,"error":"missing or malformed bearer token"}`))
	}))
	defer srv.Close()

	c, err := client.New(srv.URL)
	require.NoError(t, err)
	_, err = c.Versions(context.Background())
	require.Error(t, err)
	assert.Equal(t, 1, calls)
}

// ─── pairing and devices ─────────────────────────────────────────────────────

func TestGeneratePairingCode_Success_ReturnsCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v0/auth/pairing", r.URL.Path)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"success":true,"data":{"code":"ABC123","expires_at":"2026-09-16T15:00:00Z"}}`))
	}))
	defer srv.Close()

	c, err := client.New(srv.URL)
	require.NoError(t, err)
	pc, err := c.GeneratePairingCode(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "ABC123", pc.Code)
}

func TestRedeemPairingCode_Success_ReturnsToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v0/auth/pairing/redeem", r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{"code":"ABC123","device_id":"cli-host","label":"cli@host"}`, string(body))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"success":true,"data":{"token":"tok-xyz"}}`))
	}))
	defer srv.Close()

	c, err := client.New(srv.URL)
	require.NoError(t, err)
	token, err := c.RedeemPairingCode(context.Background(), "ABC123", "cli-host", "cli@host")
	require.NoError(t, err)
	assert.Equal(t, "tok-xyz", token)
}

func TestListDevices_Success_ReturnsDevices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"data":[{"id":"d1","label":"cli@host","state":"active","paired_at":"2026-09-16T15:00:00Z","last_seen_at":"2026-09-16T15:05:00Z"}]}`))
	}))
	defer srv.Close()

	c, err := client.New(srv.URL)
	require.NoError(t, err)
	devices, err := c.ListDevices(context.Background())
	require.NoError(t, err)
	require.Len(t, devices, 1)
	assert.Equal(t, "d1", devices[0].ID)
}

func TestRevokeDevice_Success_ReturnsNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v0/auth/devices/d1", r.URL.Path)
		assert.Equal(t, http.MethodDelete, r.Method)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()

	c, err := client.New(srv.URL)
	require.NoError(t, err)
	assert.NoError(t, c.RevokeDevice(context.Background(), "d1"))
}

func TestSystemPath_StatusGetsAndSetupPosts(t *testing.T) {
	testCases := []struct {
		name       string
		call       func(*client.Client) (apidto.PathStatusDTO, error)
		wantMethod string
	}{
		{
			name: "status",
			call: func(c *client.Client) (apidto.PathStatusDTO, error) {
				return c.PathStatus(context.Background())
			},
			wantMethod: http.MethodGet,
		},
		{
			name: "setup",
			call: func(c *client.Client) (apidto.PathStatusDTO, error) {
				return c.SetupPath(context.Background())
			},
			wantMethod: http.MethodPost,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			srv, rec := fakeDaemon(t, http.StatusOK,
				`{"success":true,"data":{"bin_dir":"/home/u/.quiver/bin","on_path":true,"configured":true,"files":["/home/u/.zshrc"]}}`)

			status, err := tc.call(newClient(t, srv))

			require.NoError(t, err)
			assert.Equal(t, tc.wantMethod, rec.method)
			assert.Equal(t, "/v0/system/path", rec.path)
			assert.True(t, status.OnPath)
			assert.True(t, status.Configured)
			assert.Equal(t, []string{"/home/u/.zshrc"}, status.Files)
		})
	}
}

// TestClient_ConcurrentRequests_TokenAccessDoesNotRace has no assertions of
// its own — under `go test -race`, a data race on the token field fails the
// test by itself. Concurrent requests are a real shape for this client
// (e.g. a caller firing off parallel status checks), and roundtrip mutates
// c.token on a 401 recovery while send reads it to build every outbound
// request's Authorization header.
func TestClient_ConcurrentRequests_TokenAccessDoesNotRace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"error":"missing or malformed bearer token"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"data":{"version":"1.0.0","build_id":"abc","api":{"supported":["v0"],"latest":"v0"}}}`))
	}))
	defer srv.Close()

	c, err := client.New(srv.URL, client.WithUnauthorizedHandler(
		func(_ context.Context, _ *client.Client) (string, error) {
			return "fresh-token", nil
		},
	))
	require.NoError(t, err)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.Versions(context.Background())
		}()
	}
	wg.Wait()
}

func TestShutdown_ReturnsProcessToWaitFor(t *testing.T) {
	srv, rec := fakeDaemon(t, http.StatusOK,
		`{"success":true,"data":{"pid":42,"exe":"/q/quiver","args":["daemon","--host","unix://"]}}`)
	c := newClient(t, srv)

	got, err := c.Shutdown(context.Background())

	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, rec.method)
	assert.Equal(t, "/v0/system/shutdown", rec.path)
	assert.Equal(t, apidto.ShutdownDTO{PID: 42, Exe: "/q/quiver", Args: []string{"daemon", "--host", "unix://"}}, got)
}

func serveCounted(
	t *testing.T,
	inner net.Listener,
) *countingListener {
	t.Helper()

	ln := newCountingListener(inner)
	srv := &http.Server{Handler: http.HandlerFunc(writeStatusOK)}
	go func() {
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() {
		_ = srv.Close()
	})
	return ln
}

func writeStatusOK(
	w http.ResponseWriter,
	_ *http.Request,
) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func awaitOneClosed(
	t *testing.T,
	ln *countingListener,
) {
	t.Helper()

	select {
	case <-ln.signal:
	case <-time.After(5 * time.Second):
		t.Fatal("the client left a connection open")
	}
}

func TestClient_UnixSocket_ManyShortLivedClients_LeaveNoConnectionOpen(
	t *testing.T,
) {
	inner, err := net.Listen("unix", filepath.Join(testutil.SocketDir(t), "quiver.sock"))
	require.NoError(t, err)
	ln := serveCounted(t, inner)
	const clients = 25

	for i := 0; i < clients; i++ {
		c, err := client.New("unix://" + inner.Addr().String())
		require.NoError(t, err)
		require.NoError(t, c.Health(context.Background()))
	}
	for i := 0; i < clients; i++ {
		awaitOneClosed(t, ln)
	}

	assert.EqualValues(t, clients, ln.accepted.Load())
	assert.Zero(t, ln.open())
}

func TestClient_TCP_ManyShortLivedClients_ReuseOneConnection(
	t *testing.T,
) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ln := serveCounted(t, inner)

	for i := 0; i < 25; i++ {
		c, err := client.New("tcp://" + inner.Addr().String())
		require.NoError(t, err)
		require.NoError(t, c.Health(context.Background()))
	}

	assert.LessOrEqual(t, ln.accepted.Load(), int32(2), "the shared pool bounds idle connections")
}
