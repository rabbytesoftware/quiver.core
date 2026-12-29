package partial_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/internal/line"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/strategies/internal/partial"
)

type cutOff struct {
	*httptest.Server
	first  http.HandlerFunc
	then   http.HandlerFunc
	ranges []string
}

func serve(
	t *testing.T,
	first http.HandlerFunc,
	then http.HandlerFunc,
) *cutOff {
	t.Helper()
	c := &cutOff{first: first, then: then}
	c.Server = httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		c.ranges = append(c.ranges, r.Header.Get("Range"))
		if len(c.ranges) == 1 {
			c.first(w, r)
			return
		}
		c.then(w, r)
	}))
	t.Cleanup(c.Close)
	return c
}

func half(
	header string,
	value string,
) http.HandlerFunc {
	return func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		if header != "" {
			w.Header().Set(header, value)
		}
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write([]byte("01234"))
		_ = http.NewResponseController(w).Flush()
		panic(http.ErrAbortHandler)
	}
}

func whole(
	etag string,
	content string,
) http.HandlerFunc {
	return func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("ETag", etag)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader([]byte(content)))
	}
}

func answering(
	status int,
	headers map[string]string,
	content string,
) http.HandlerFunc {
	return func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		if r.Header.Get("Range") == "" {
			whole(`"v1"`, "0123456789")(w, r)
			return
		}
		for name, value := range headers {
			w.Header().Set(name, value)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(content))
	}
}

func fetch(
	url string,
	path string,
) error {
	file, resp, _, err := partial.Open(context.Background(), http.DefaultClient, url, path)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, resp.Body)
	return partial.Settle(path, errors.Join(err, resp.Body.Close(), file.Close()))
}

func TestOpen_CutOff_GoesOn(
	t *testing.T,
) {
	const date = "Tue, 29 Dec 2026 12:00:00 GMT"
	since, err := http.ParseTime(date)
	require.NoError(t, err)
	testCases := []struct {
		name   string
		first  http.HandlerFunc
		then   http.HandlerFunc
		ranges []string
		want   string
	}{
		{name: "with the rest", first: half("ETag", `"v1"`), then: whole(`"v1"`, "0123456789"), ranges: []string{"", "bytes=5-"}, want: "0123456789"},
		{name: "with the rest, by date", first: half("Last-Modified", date), then: func(w http.ResponseWriter, r *http.Request) {
			http.ServeContent(w, r, "", since, bytes.NewReader([]byte("0123456789")))
		}, ranges: []string{"", "bytes=5-"}, want: "0123456789"},
		{name: "from the start when the file changed", first: half("ETag", `"v1"`), then: whole(`"v2"`, "abcdefghij"), ranges: []string{"", "bytes=5-"}, want: "abcdefghij"},
		{name: "from the start when the server has no ranges", first: half("ETag", `"v1"`), then: answering(http.StatusOK, nil, "0123456789"), ranges: []string{"", "bytes=5-"}, want: "0123456789"},
		{name: "from the start when nothing names the version", first: half("", ""), then: whole(`"v1"`, "0123456789"), ranges: []string{"", ""}, want: "0123456789"},
		{name: "from the start when the version is weak", first: half("ETag", `W/"v1"`), then: whole(`W/"v1"`, "0123456789"), ranges: []string{"", ""}, want: "0123456789"},
		{name: "from the start when the rest is of another version", first: half("ETag", `"v1"`), then: answering(http.StatusPartialContent, map[string]string{"ETag": `"v2"`, "Content-Range": "bytes 5-9/10"}, "fghij"), ranges: []string{"", "bytes=5-", ""}, want: "0123456789"},
		{name: "from the start when the rest begins elsewhere", first: half("ETag", `"v1"`), then: answering(http.StatusPartialContent, map[string]string{"Content-Range": "bytes 0-9/10"}, "0123456789"), ranges: []string{"", "bytes=5-", ""}, want: "0123456789"},
		{name: "from the start when it isn't the whole rest", first: half("ETag", `"v1"`), then: answering(http.StatusPartialContent, map[string]string{"Content-Range": "bytes 5-6/10"}, "56"), ranges: []string{"", "bytes=5-", ""}, want: "0123456789"},
		{name: "from the start when the range is refused", first: half("ETag", `"v1"`), then: answering(http.StatusRequestedRangeNotSatisfiable, nil, ""), ranges: []string{"", "bytes=5-", ""}, want: "0123456789"},
		{name: "from the start when the whole comes encoded", first: half("ETag", `"v1"`), then: answering(http.StatusOK, map[string]string{"Content-Encoding": "gzip"}, "packed"), ranges: []string{"", "bytes=5-", ""}, want: "0123456789"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			server, dst := serve(t, tc.first, tc.then), filepath.Join(t.TempDir(), "file")
			require.Error(t, fetch(server.URL, dst))

			err := fetch(server.URL, dst)

			require.NoError(t, err)
			written, err := os.ReadFile(dst)
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(written))
			assert.Equal(t, tc.ranges, server.ranges)
			assert.NoFileExists(t, dst+config.MarkSuffix)
		})
	}
}

func TestOpen_WhatACutOffLeaves(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		first http.HandlerFunc
		left  bool
	}{
		{name: "a half that can go on", first: half("ETag", `"v1"`), left: true},
		{name: "nothing when it can't", first: half("", "")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			server, dst := serve(t, tc.first, nil), filepath.Join(t.TempDir(), "file")

			err := fetch(server.URL, dst)

			require.Error(t, err)
			_, statErr := os.Stat(dst)
			assert.Equal(t, tc.left, statErr == nil)
			_, statErr = os.Stat(dst + config.MarkSuffix)
			assert.Equal(t, tc.left, statErr == nil)
		})
	}
}

func TestOpen_AnotherAddress_StartsAgain(
	t *testing.T,
) {
	server, dst := serve(t, half("ETag", `"v1"`), whole(`"v1"`, "abcdefghij")), filepath.Join(t.TempDir(), "file")
	require.Error(t, fetch(server.URL+"/v1", dst))

	require.NoError(t, fetch(server.URL+"/v2", dst))

	written, err := os.ReadFile(dst)
	require.NoError(t, err)
	assert.Equal(t, "abcdefghij", string(written))
	assert.Equal(t, []string{"", ""}, server.ranges)
}

func TestOpen_ARefusal_KeepsTheHalf(
	t *testing.T,
) {
	server, dst := serve(t, half("ETag", `"v1"`), answering(http.StatusServiceUnavailable, nil, "")), filepath.Join(t.TempDir(), "file")
	require.Error(t, fetch(server.URL, dst))

	err := fetch(server.URL, dst)

	require.ErrorContains(t, err, "HTTP 503")
	written, err := os.ReadFile(dst)
	require.NoError(t, err)
	assert.Equal(t, "01234", string(written))
	assert.FileExists(t, dst+config.MarkSuffix)
}

func tagged(
	t *testing.T,
) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		w.Header().Set("ETag", `"v1"`)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func occupied(
	t *testing.T,
	path string,
) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(path, "held"), 0o750))
}

func TestOpen_WhatCannotBeWritten(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		suffix string
	}{
		{name: "the file"},
		{name: "the mark", suffix: config.MarkSuffix},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			path := filepath.Join(t.TempDir(), "file")
			occupied(t, path+tc.suffix)

			err := fetch(tagged(t), path)

			assert.Error(t, err)
		})
	}
}

func TestOpen_AnAddressThatIsNone(
	t *testing.T,
) {
	err := fetch("http://\x00", filepath.Join(t.TempDir(), "file"))

	assert.Error(t, err)
}

func TestSettle(
	t *testing.T,
) {
	failure := errors.New("cut off")
	testCases := []struct {
		name     string
		isMarked bool
		failure  error
		left     []string
	}{
		{name: "whole", isMarked: true, left: []string{"file"}},
		{name: "a half with a mark", isMarked: true, failure: failure, left: []string{"file", "file" + config.MarkSuffix}},
		{name: "a half without one", failure: failure},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			dir := t.TempDir()
			path := filepath.Join(dir, "file")
			require.NoError(t, os.WriteFile(path, nil, 0o600))
			if tc.isMarked {
				require.NoError(t, os.WriteFile(path+config.MarkSuffix, nil, 0o600))
			}

			err := partial.Settle(path, tc.failure)

			require.ErrorIs(t, err, tc.failure)
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			var left []string
			for _, entry := range entries {
				left = append(left, entry.Name())
			}
			assert.Equal(t, tc.left, left)
		})
	}
}

func TestForsake_OnlyACancelledHalfGoes(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		isMarked bool
		failure  error
		isLeft   bool
	}{
		{name: "a cancelled half", isMarked: true, failure: line.ErrCancelled},
		{name: "a whole file is no half", failure: line.ErrCancelled, isLeft: true},
		{name: "one that was cut off", isMarked: true, failure: errors.New("cut off"), isLeft: true},
		{name: "one that arrived", isLeft: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			path := filepath.Join(t.TempDir(), "file")
			require.NoError(t, os.WriteFile(path, nil, 0o600))
			if tc.isMarked {
				require.NoError(t, os.WriteFile(path+config.MarkSuffix, nil, 0o600))
			}

			err := partial.Forsake(path, tc.failure)

			require.ErrorIs(t, err, tc.failure)
			_, statErr := os.Stat(path)
			assert.Equal(t, tc.isLeft, statErr == nil)
		})
	}
}
