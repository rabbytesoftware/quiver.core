package strategies_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/strategies"
)

const (
	contentSize = 256 * 1024
	halfway     = contentSize / 2
)

type fileServer struct {
	content     []byte
	etag        string
	ranges      []string
	ignoreRange bool
	ignoreMark  bool
	chunked     bool
}

func (s *fileServer) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	s.ranges = append(s.ranges, r.Header.Get("Range"))
	if s.etag != "" {
		w.Header().Set("ETag", s.etag)
	}
	if s.ignoreMark {
		r.Header.Del("If-Range")
	}
	if s.chunked {
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		_, _ = w.Write(s.content)
		return
	}
	if s.ignoreRange {
		w.Header().Set("Content-Length", strconv.Itoa(len(s.content)))
		_, _ = w.Write(s.content)
		return
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(s.content))
}

func served(
	t *testing.T,
	server http.Handler,
) string {
	t.Helper()
	running := httptest.NewServer(server)
	t.Cleanup(running.Close)
	return running.URL
}

func contentOf(
	fill byte,
) []byte {
	content := bytes.Repeat([]byte{fill}, contentSize)
	content[0] = '<'
	content[contentSize-1] = '>'
	return content
}

func holdHalf(
	t *testing.T,
	content []byte,
	mark string,
) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "file.part")
	require.NoError(t, os.WriteFile(dst, content[:halfway], 0o600))
	if mark != "" {
		require.NoError(t, os.WriteFile(dst+".mark", []byte(mark), 0o600))
	}
	return dst
}

type reports struct {
	received []int64
	total    *int64
}

func (r *reports) add(
	received int64,
	total *int64,
) {
	r.received = append(r.received, received)
	r.total = total
}

func ignoreReport(
	int64,
	*int64,
) {
}

func assertHolds(
	t *testing.T,
	dst string,
	want []byte,
	wantMark string,
) {
	t.Helper()
	got, err := os.ReadFile(dst)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(want, got), "the file is not the one served: %d bytes", len(got))
	mark, err := os.ReadFile(dst + ".mark")
	if wantMark == "" {
		assert.ErrorIs(t, err, fs.ErrNotExist)
		return
	}
	require.NoError(t, err)
	assert.Equal(t, wantMark, string(mark))
}

func TestResume_WhatTheServerCanDo(
	t *testing.T,
) {
	old, current := contentOf('a'), contentOf('b')
	continued := "bytes=" + strconv.Itoa(halfway) + "-"
	testCases := []struct {
		name       string
		server     *fileServer
		held       []byte
		mark       string
		wantRanges []string
	}{
		{"continues", &fileServer{content: old, etag: `"1"`}, old, `"1"`, []string{continued}},
		{"cannot continue", &fileServer{content: old, etag: `"1"`, ignoreRange: true}, old, `"1"`, []string{continued}},
		{"the file changed", &fileServer{content: current, etag: `"2"`}, old, `"1"`, []string{continued}},
		{
			"the file changed and the server continues anyway",
			&fileServer{content: current, etag: `"2"`, ignoreMark: true},
			old, `"1"`,
			[]string{continued, ""},
		},
		{"the half has no mark", &fileServer{content: current, etag: `"2"`}, old, "", []string{""}},
		{"the server gives no mark", &fileServer{content: current}, old, "", []string{""}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dst := holdHalf(t, tc.held, tc.mark)

			err := strategies.Resume(t.Context(), config.Default(), served(t, tc.server), dst, ignoreReport)

			require.NoError(t, err)
			assertHolds(t, dst, tc.server.content, tc.server.etag)
			assert.Equal(t, tc.wantRanges, tc.server.ranges)
		})
	}
}

func TestResume_FileAlreadyWhole_FetchesNothing(
	t *testing.T,
) {
	content := contentOf('a')
	server := &fileServer{content: content, etag: `"1"`}
	dst := holdHalf(t, content, `"1"`)
	require.NoError(t, os.WriteFile(dst, content, 0o600))
	var reported []int64

	err := strategies.Resume(t.Context(), config.Default(), served(t, server), dst, func(received int64, _ *int64) {
		reported = append(reported, received)
	})

	require.NoError(t, err)
	assertHolds(t, dst, content, `"1"`)
	assert.Equal(t, []int64{contentSize}, reported)
	assert.Equal(t, []string{"bytes=" + strconv.Itoa(contentSize) + "-"}, server.ranges)
}

func TestResume_FileShorterThanTheHalf_StartsOver(
	t *testing.T,
) {
	content := contentOf('a')
	server := &fileServer{content: content[:halfway/2], etag: `"1"`}
	dst := holdHalf(t, content, `"1"`)

	err := strategies.Resume(t.Context(), config.Default(), served(t, server), dst, ignoreReport)

	require.NoError(t, err)
	assertHolds(t, dst, server.content, `"1"`)
}

func TestResume_ReportsBytesFromWhereItContinues(
	t *testing.T,
) {
	content := contentOf('a')
	size := int64(contentSize)
	testCases := []struct {
		name      string
		server    *fileServer
		wantFirst int64
		wantTotal *int64
	}{
		{"continued", &fileServer{content: content, etag: `"1"`}, halfway, &size},
		{"started over", &fileServer{content: content, etag: `"1"`, ignoreRange: true}, 0, &size},
		{"no size", &fileServer{content: content, etag: `"1"`, chunked: true}, 0, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			told := &reports{}

			err := strategies.Resume(t.Context(), config.Default(), served(t, tc.server), holdHalf(t, content, `"1"`), told.add)

			require.NoError(t, err)
			assert.Equal(t, tc.wantFirst, told.received[0])
			assert.IsIncreasing(t, told.received)
			assert.Equal(t, int64(contentSize), told.received[len(told.received)-1])
			assert.Equal(t, tc.wantTotal, told.total)
		})
	}
}

func TestResume_StoppedHalfway_ContinuesFromWhatItKept(
	t *testing.T,
) {
	content := contentOf('a')
	server := &fileServer{content: content, etag: `"1"`}
	stopping := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", server.etag)
		w.Header().Set("Content-Length", strconv.Itoa(contentSize))
		_, _ = w.Write(content[:halfway])
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	})
	dst := filepath.Join(t.TempDir(), "file.part")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	err := strategies.Resume(ctx, config.Default(), served(t, stopping), dst, func(received int64, _ *int64) {
		if received == halfway {
			stop()
		}
	})
	require.ErrorIs(t, err, context.Canceled)
	assertHolds(t, dst, content[:halfway], `"1"`)

	require.NoError(t, strategies.Resume(t.Context(), config.Default(), served(t, server), dst, ignoreReport))
	assertHolds(t, dst, content, `"1"`)
	assert.Equal(t, []string{"bytes=" + strconv.Itoa(halfway) + "-"}, server.ranges)
}

func TestResume_ConnectionCutShort_KeepsTheHalf(
	t *testing.T,
) {
	content := contentOf('a')
	cut := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", `"1"`)
		w.Header().Set("Content-Length", strconv.Itoa(contentSize))
		_, _ = w.Write(content[:halfway])
	})
	dst := filepath.Join(t.TempDir(), "file.part")

	err := strategies.Resume(t.Context(), config.Default(), served(t, cut), dst, ignoreReport)

	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assertHolds(t, dst, content[:halfway], `"1"`)
}

type trickle struct {
	pause time.Duration
	left  int
	now   time.Time
}

func (b *trickle) RoundTrip(
	*http.Request,
) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, ContentLength: -1, Body: b}, nil
}

func (b *trickle) Read(
	chunk []byte,
) (int, error) {
	if b.left == 0 {
		return 0, io.EOF
	}
	b.now = b.now.Add(b.pause)
	b.left--
	return 1, nil
}

func (b *trickle) Close() error {
	return nil
}

func fetchTrickle(
	t *testing.T,
	server *trickle,
) error {
	t.Helper()
	cfg := config.Default()
	cfg.HTTPClient = &http.Client{Transport: server}
	cfg.Now = func() time.Time { return server.now }
	return strategies.Resume(t.Context(), cfg, "http://slow", filepath.Join(t.TempDir(), "f"), ignoreReport)
}

func TestResume_ServerTooSlow_EndsAfterTheLimit(
	t *testing.T,
) {
	began := time.Now()
	server := &trickle{pause: time.Second, left: 1000, now: began}

	err := fetchTrickle(t, server)

	require.ErrorIs(t, err, strategies.ErrTooSlow)
	assert.Equal(t, config.DefaultSlowLimit, server.now.Sub(began))
}

func TestResume_ServerSlowOnlyForAMoment_IsWaitedFor(
	t *testing.T,
) {
	require.NoError(t, fetchTrickle(t, &trickle{pause: time.Second, left: 59, now: time.Now()}))
}

type idleTimer struct {
	limits []time.Duration
	then   func()
}

func (i *idleTimer) after(
	limit time.Duration,
	then func(),
) config.Timer {
	i.limits = append(i.limits, limit)
	i.then = then
	return i
}

func (i *idleTimer) Reset(
	limit time.Duration,
) bool {
	i.limits = append(i.limits, limit)
	return true
}

func (i *idleTimer) Stop() bool {
	return true
}

func (i *idleTimer) client(
	content []byte,
) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		silent := silence{ended: r.Context().Done(), timer: i}
		if len(content) == 0 {
			_, err := silent.Read(nil)
			return nil, err
		}
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{}, ContentLength: -1,
			Body: io.NopCloser(io.MultiReader(bytes.NewReader(content), silent)),
		}, nil
	})}
}

type roundTrip func(
	r *http.Request,
) (*http.Response, error)

func (f roundTrip) RoundTrip(
	r *http.Request,
) (*http.Response, error) {
	return f(r)
}

type silence struct {
	ended <-chan struct{}
	timer *idleTimer
}

func (s silence) Read(
	[]byte,
) (int, error) {
	s.timer.then()
	<-s.ended
	return 0, context.Canceled
}

func TestResume_ServerStopsSending_Stalls(
	t *testing.T,
) {
	testCases := []struct {
		name string
		sent []byte
	}{
		{"before answering", nil},
		{"in the middle", contentOf('a')[:halfway]},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			checkStall(t, tc.sent)
		})
	}
}

func checkStall(
	t *testing.T,
	sent []byte,
) {
	t.Helper()
	timer := &idleTimer{}
	cfg := config.Default()
	cfg.HTTPClient, cfg.After = timer.client(sent), timer.after

	err := strategies.Resume(t.Context(), cfg, "http://silent", filepath.Join(t.TempDir(), "f"), ignoreReport)

	require.ErrorIs(t, err, strategies.ErrStalled)
	for _, limit := range timer.limits {
		assert.Equal(t, config.DefaultIdleTimeout, limit)
	}
}

func encodedServer(
	encoding string,
	content []byte,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", `"1"`)
		w.Header().Set("Content-Encoding", encoding)
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		_, _ = w.Write(content)
	})
}

func gzipped(
	t *testing.T,
	content []byte,
) []byte {
	t.Helper()
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	_, err := writer.Write(content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return packed.Bytes()
}

func TestResume_AnswerCompressedThoughNobodyAsked_KeepsTheFileItself(
	t *testing.T,
) {
	content := contentOf('a')
	told := &reports{}
	dst := holdHalf(t, content, `"1"`)

	err := strategies.Resume(t.Context(), config.Default(), served(t, encodedServer("gzip", gzipped(t, content))), dst, told.add)

	require.NoError(t, err)
	assertHolds(t, dst, content, "")
	assert.Nil(t, told.total)
}

func TestResume_AnswerInAFormItCannotRead_IsRefused(
	t *testing.T,
) {
	content := contentOf('a')
	dst := holdHalf(t, content, `"1"`)

	err := strategies.Resume(t.Context(), config.Default(), served(t, encodedServer("br", content)), dst, ignoreReport)

	require.ErrorIs(t, err, strategies.ErrUnknownEncoding)
	assertHolds(t, dst, content[:halfway], `"1"`)
}

func TestResume_Failures(
	t *testing.T,
) {
	missing := served(t, http.NotFoundHandler())
	testCases := []struct {
		name    string
		url     string
		dst     string
		wantErr string
	}{
		{"the server refuses", missing, filepath.Join(t.TempDir(), "f"), "HTTP 404"},
		{"the address is not one", "http://[::1", filepath.Join(t.TempDir(), "f"), "missing ']'"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := strategies.Resume(t.Context(), config.Default(), tc.url, tc.dst, ignoreReport)

			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestResume_TheFolderIsGone(
	t *testing.T,
) {
	url := served(t, &fileServer{content: contentOf('a')})
	dst := filepath.Join(t.TempDir(), "gone", "f")

	err := strategies.Resume(t.Context(), config.Default(), url, dst, ignoreReport)

	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestResume_RefusedWhileHoldingAHalf_KeepsIt(
	t *testing.T,
) {
	content := contentOf('a')
	dst := holdHalf(t, content, `"1"`)

	err := strategies.Resume(t.Context(), config.Default(), served(t, http.NotFoundHandler()), dst, ignoreReport)

	require.ErrorContains(t, err, "HTTP 404")
	assertHolds(t, dst, content[:halfway], `"1"`)
}
