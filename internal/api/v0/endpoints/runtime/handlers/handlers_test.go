package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/runtime/handlers"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

const encodedNS = "/v0/runtime/github.com%2Fuser%2Frepo"

func setup(rt *mocks.RuntimeService) (*handlers.Handlers, *gin.Engine) {
	if rt == nil {
		rt = &mocks.RuntimeService{}
	}
	h := handlers.New(rt)
	r := gin.New()
	r.UseRawPath = true
	r.UnescapePathValues = true
	r.POST("/v0/runtime/:ns/:method", h.Execute)
	return h, r
}

func TestExecute_Accepted(t *testing.T) {
	_, r := setup(nil)
	body := bytes.NewBufferString(`{"variables":{"KEY":"val"}}`)
	req := httptest.NewRequest(http.MethodPost, "/v0/runtime/github.com%2Fuser%2Frepo/run", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusAccepted, w.Code)
}

func TestExecute_StateViolation(t *testing.T) {
	rt := &mocks.RuntimeService{ExecuteErr: apperrors.ErrStateViolation}
	_, r := setup(rt)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v0/runtime/github.com%2Fuser%2Frepo/run", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestInstall_Accepted(t *testing.T) {
	rt := &mocks.RuntimeService{InstallStarted: true}
	_, r := setup(rt)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/install", nil))
	assert.Equal(t, http.StatusAccepted, w.Code)
}

func TestInstall_NoOp_Returns200(t *testing.T) {
	rt := &mocks.RuntimeService{InstallStarted: false}
	_, r := setup(rt)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/install", nil))
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestInstall_StateViolation(t *testing.T) {
	rt := &mocks.RuntimeService{InstallErr: apperrors.ErrStateViolation}
	_, r := setup(rt)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/install", nil))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestUpdate_StatusFollowsWhetherAnUpdateStarted(t *testing.T) {
	testCases := []struct {
		name    string
		method  string
		started bool
		err     error
		want    int
	}{
		{name: "an update that started", method: "update", started: true, want: http.StatusAccepted},
		{name: "nothing newer is an idempotent no-op", method: "update", want: http.StatusOK},
		{name: "the legacy _update spelling", method: "_update", want: http.StatusOK},
		{name: "a rejected bracket", method: "update", err: apperrors.ErrStateViolation, want: http.StatusUnprocessableEntity},
		{name: "a row that is not catalogued", method: "update", err: apperrors.ErrNotFound, want: http.StatusNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, r := setup(&mocks.RuntimeService{UpdateStarted: tc.started, UpdateErr: tc.err})
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, encodedNS+"/"+tc.method, nil)

			r.ServeHTTP(w, req)

			assert.Equal(t, tc.want, w.Code)
		})
	}
}

func TestUninstall_Accepted(t *testing.T) {
	_, r := setup(nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/uninstall", nil))
	assert.Equal(t, http.StatusAccepted, w.Code)
}

func TestUninstall_StateViolation(t *testing.T) {
	rt := &mocks.RuntimeService{UninstallErr: apperrors.ErrStateViolation}
	_, r := setup(rt)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/uninstall", nil))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestUninstall_DependentsExist(t *testing.T) {
	rt := &mocks.RuntimeService{UninstallErr: apperrors.ErrDependentsExist}
	_, r := setup(rt)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/uninstall", nil))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestStop_Accepted(t *testing.T) {
	_, r := setup(nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/stop", nil))
	assert.Equal(t, http.StatusAccepted, w.Code)
}

func TestStop_StateViolation(t *testing.T) {
	rt := &mocks.RuntimeService{StopErr: apperrors.ErrStateViolation}
	_, r := setup(rt)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/stop", nil))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestExecute_MethodNotFound_Returns404(t *testing.T) {
	rt := &mocks.RuntimeService{ExecuteErr: apperrors.ErrMethodNotFound}
	_, r := setup(rt)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v0/runtime/github.com%2Fuser%2Frepo/nonexistent", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestExecute_LifecycleExecute_Accepted(t *testing.T) {
	_, r := setup(nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/execute", nil))
	assert.Equal(t, http.StatusAccepted, w.Code)
}

func TestExecute_LifecycleExecute_StateViolation(t *testing.T) {
	rt := &mocks.RuntimeService{ExecuteErr: apperrors.ErrStateViolation}
	_, r := setup(rt)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/execute", nil))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestInstall_MethodNotFound_Returns404(t *testing.T) {
	rt := &mocks.RuntimeService{InstallErr: apperrors.ErrMethodNotFound}
	_, r := setup(rt)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, encodedNS+"/install", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
}

// ─── reserved variables ──────────────────────────────────────────────────────

// Wired to the real usecase rather than a stub: the point is that a request
// setting a built-in is refused before anything is executed, and that the
// client is told which variable was refused rather than silently ignored.
func setupWithRealUsecase() *gin.Engine {
	a, rt := &ucmocks.MockArrow{}, &ucmocks.MockRuntime{}
	uc := usecases.NewRuntimeUsecase(a, rt, lifecycle.New(a, rt, &ucmocks.MockGraph{}))
	r := gin.New()
	r.UseRawPath = true
	r.UnescapePathValues = true
	r.POST("/v0/runtime/:ns/:method", handlers.New(uc).Execute)
	return r
}

func TestExecute_ReservedVariable_Returns400NamingIt(t *testing.T) {
	methods := []string{"install", "uninstall", "execute", "update", "custom"}

	for _, method := range methods {
		for _, name := range domain.ReservedVariableNames() {
			t.Run(method+"/"+name, func(t *testing.T) {
				r := setupWithRealUsecase()
				body := bytes.NewBufferString(`{"variables":{"` + name + `":"hijacked"}}`)
				req := httptest.NewRequest(http.MethodPost, encodedNS+"/"+method, body)
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()

				r.ServeHTTP(w, req)

				assert.Equal(t, http.StatusBadRequest, w.Code)

				var env struct {
					Success bool   `json:"success"`
					Error   string `json:"error"`
				}
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
				assert.False(t, env.Success)
				assert.Contains(t, env.Error, name)
			})
		}
	}
}

func TestExecute_NonReservedVariable_IsAccepted(t *testing.T) {
	r := setupWithRealUsecase()
	body := bytes.NewBufferString(`{"variables":{"PORT":"8080"}}`)
	req := httptest.NewRequest(http.MethodPost, encodedNS+"/execute", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusAccepted, w.Code)
}

// ─── settling ────────────────────────────────────────────────────────────────

func TestRuntimeReads_ReportSettlingRows(t *testing.T) {
	const settlingNS = domain.Namespace("github.com/user/repo")
	svc := &mocks.RuntimeService{
		GetRuntimeResult: &domainRuntime.ArrowRuntime{Ref: settlingNS, State: domain.ArrowStateOutdated},
		ListRuntimesResult: []domainRuntime.ArrowRuntime{
			{Ref: settlingNS, State: domain.ArrowStateOutdated},
			{Ref: "github.com/user/other", State: domain.ArrowStateReady},
		},
		SettlingNamespaces: map[domain.Namespace]bool{settlingNS: true},
	}
	h := handlers.New(svc)
	r := gin.New()
	r.UseRawPath = true
	r.UnescapePathValues = true
	r.GET("/v0/runtime", h.List)
	r.GET("/v0/runtime/:ns", h.Get)

	testCases := []struct {
		name string
		path string
		want map[string]bool
	}{
		{name: "one runtime", path: encodedNS, want: map[string]bool{"github.com/user/repo": true}},
		{name: "every runtime", path: "/v0/runtime", want: map[string]bool{
			"github.com/user/repo":  true,
			"github.com/user/other": false,
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			require.Equal(t, http.StatusOK, w.Code)

			got := map[string]bool{}
			for _, rt := range decodeRuntimes(t, w.Body.Bytes()) {
				got[rt.Namespace] = rt.Settling
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

func decodeRuntimes(t *testing.T, body []byte) []apidto.ArrowRuntimeDTO {
	t.Helper()
	var list struct {
		Data []apidto.ArrowRuntimeDTO `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err == nil {
		return list.Data
	}
	var one struct {
		Data apidto.ArrowRuntimeDTO `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &one))
	return []apidto.ArrowRuntimeDTO{one.Data}
}

type askedOutput struct {
	ns     domain.Namespace
	method string
	since  int64
	wait   bool
}

func printing(
	parts chan domainRuntime.Output,
	asked chan<- askedOutput,
	err error,
) *mocks.RuntimeService {
	return &mocks.RuntimeService{ReadOutputFn: func(ctx context.Context, ns domain.Namespace, method string, since int64, wait bool) (domainRuntime.Output, error) {
		asked <- askedOutput{ns: ns, method: method, since: since, wait: wait}
		select {
		case part := <-parts:
			return part, err
		case <-ctx.Done():
			return domainRuntime.Output{}, ctx.Err()
		}
	}}
}

func outputServer(
	t *testing.T,
	svc *mocks.RuntimeService,
) *httptest.Server {
	t.Helper()
	h, r := setup(svc)
	r.GET("/v0/runtime/:ns/output", func(c *gin.Context) {
		if websocket.IsWebSocketUpgrade(c.Request) {
			h.FollowOutput(c)
			return
		}
		h.ReadOutput(c)
	})
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

const outputPath = "/v0/runtime/github.com%2Fuser%2Frepo/output"

func bodyOf(
	t *testing.T,
	url string,
) (int, string) {
	t.Helper()
	resp, err := http.Get(url)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(body)
}

func TestReadOutput(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		query  string
		err    error
		asked  []askedOutput
		status int
		body   string
	}{
		{
			name: "execute from the start", asked: []askedOutput{{"github.com/user/repo", "_execute", 0, false}}, status: http.StatusOK,
			body: `{"success":true,"error":null,"data":{"method":"execute","text":"hi\n","next":3,"reset":false,"running":true}}`,
		},
		{
			name: "a method of its own, waiting", query: "?method=backup&since=7&wait=true",
			asked: []askedOutput{{"github.com/user/repo", "backup", 7, true}}, status: http.StatusOK,
			body: `{"success":true,"error":null,"data":{"method":"backup","text":"hi\n","next":3,"reset":false,"running":true}}`,
		},
		{
			name: "never ran", err: apperrors.ErrOutputNotFound, asked: []askedOutput{{"github.com/user/repo", "_execute", 0, false}}, status: http.StatusNotFound,
			body: `{"success":false,"error":"method has no output","code":"output_not_found","namespace":"github.com/user/repo"}`,
		},
		{name: "no offset", query: "?since=-1", status: http.StatusBadRequest, body: `{"success":false,"error":"since must be an offset","namespace":"github.com/user/repo"}`},
		{name: "no choice", query: "?wait=maybe", status: http.StatusBadRequest, body: `{"success":false,"error":"wait must be true or false","namespace":"github.com/user/repo"}`},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			parts, asked := make(chan domainRuntime.Output, 1), make(chan askedOutput, 1)
			parts <- domainRuntime.Output{Text: "hi\n", Next: 3, Running: true}
			srv := outputServer(t, printing(parts, asked, tc.err))

			status, body := bodyOf(t, srv.URL+outputPath+tc.query)

			assert.Equal(t, tc.status, status)
			assert.JSONEq(t, tc.body, body)
			close(asked)
			var questions []askedOutput
			for question := range asked {
				questions = append(questions, question)
			}
			assert.Equal(t, tc.asked, questions)
		})
	}
}

func TestReadOutput_AClientThatLeftGetsNoAnswer(
	t *testing.T,
) {
	h, _ := setup(printing(nil, make(chan askedOutput, 1), nil))
	ctx, leave := context.WithCancel(t.Context())
	leave()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)

	h.ReadOutput(c)

	assert.Empty(t, w.Body.String())
}

func follow(
	t *testing.T,
	srv *httptest.Server,
	query string,
) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	return websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+outputPath+query, nil)
}

func TestFollowOutput_UntilTheRunEnds(
	t *testing.T,
) {
	parts, asked := make(chan domainRuntime.Output, 4), make(chan askedOutput, 4)
	parts <- domainRuntime.Output{Text: "one\n", Next: 4, Running: true}
	parts <- domainRuntime.Output{Reset: true, Running: true}
	parts <- domainRuntime.Output{Text: "two\n", Next: 4, Running: true}
	parts <- domainRuntime.Output{Next: 4}
	conn, _, err := follow(t, outputServer(t, printing(parts, asked, nil)), "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	var events []output.EventDTO
	for {
		var event output.EventDTO
		if conn.ReadJSON(&event) != nil {
			break
		}
		events = append(events, event)
	}

	assert.Equal(t, []output.EventDTO{
		{Event: "output", Text: "one\n", Next: 4},
		{Event: "output", Reset: true},
		{Event: "output", Text: "two\n", Next: 4},
		{Event: "ended"},
	}, events)
	assert.Equal(t, askedOutput{"github.com/user/repo", "_execute", 0, false}, <-asked)
	assert.Equal(t, askedOutput{"github.com/user/repo", "_execute", 4, true}, <-asked)
	assert.Equal(t, askedOutput{"github.com/user/repo", "_execute", 0, true}, <-asked)
}

func TestFollowOutput_AClientThatLeavesEndsTheReading(
	t *testing.T,
) {
	left := make(chan error, 1)
	first := true
	svc := &mocks.RuntimeService{ReadOutputFn: func(ctx context.Context, _ domain.Namespace, _ string, _ int64, _ bool) (domainRuntime.Output, error) {
		if first {
			first = false
			return domainRuntime.Output{Text: "one\n", Next: 4, Running: true}, nil
		}
		<-ctx.Done()
		left <- ctx.Err()
		return domainRuntime.Output{}, ctx.Err()
	}}
	conn, _, err := follow(t, outputServer(t, svc), "")
	require.NoError(t, err)

	require.NoError(t, conn.Close())

	assert.ErrorIs(t, <-left, context.Canceled)
}

func TestFollowOutput_IsRefusedBeforeTheUpgrade(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		query string
		want  int
	}{
		{name: "never ran", want: http.StatusNotFound},
		{name: "no offset", query: "?since=x", want: http.StatusBadRequest},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			parts := make(chan domainRuntime.Output, 1)
			parts <- domainRuntime.Output{}

			_, resp, err := follow(t, outputServer(t, printing(parts, make(chan askedOutput, 1), apperrors.ErrOutputNotFound)), tc.query)

			require.Error(t, err)
			assert.Equal(t, tc.want, resp.StatusCode)
		})
	}
}
