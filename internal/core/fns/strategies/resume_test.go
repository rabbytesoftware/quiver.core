package strategies_test

import (
	"bytes"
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

func silentAfter(
	content []byte,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(content)
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	})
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

func TestResume_ServerStopsSending_Stalls(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		server http.Handler
	}{
		{"before answering", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })},
		{"in the middle", silentAfter(contentOf('a')[:halfway])},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			config.WithIdleTimeout(50 * time.Millisecond)(&cfg)

			err := strategies.Resume(t.Context(), cfg, served(t, tc.server), filepath.Join(t.TempDir(), "f"), ignoreReport)

			require.ErrorIs(t, err, strategies.ErrStalled)
		})
	}
}

func TestResume_Failures(
	t *testing.T,
) {
	content := contentOf('a')
	missing := served(t, http.NotFoundHandler())
	testCases := []struct {
		name    string
		url     string
		dst     string
		wantErr string
	}{
		{"the server refuses", missing, filepath.Join(t.TempDir(), "f"), "HTTP 404"},
		{"the folder is gone", served(t, &fileServer{content: content}), filepath.Join(t.TempDir(), "gone", "f"), "no such file"},
		{"the address is not one", "http://[::1", filepath.Join(t.TempDir(), "f"), "missing ']'"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := strategies.Resume(t.Context(), config.Default(), tc.url, tc.dst, ignoreReport)

			require.ErrorContains(t, err, tc.wantErr)
		})
	}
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
