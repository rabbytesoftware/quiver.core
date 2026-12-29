package download_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
)

const release = "0123456789"

func releaseCutOffOnce(
	t *testing.T,
) (url string, ranges *[]string) {
	t.Helper()
	ranges = &[]string{}
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		*ranges = append(*ranges, r.Header.Get("Range"))
		w.Header().Set("ETag", `"v1"`)
		if len(*ranges) > 1 {
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader([]byte(release)))
			return
		}
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write([]byte(release[:5]))
		_ = http.NewResponseController(w).Flush()
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(server.Close)
	return server.URL, ranges
}

func namesIn(
	t *testing.T,
	dir string,
) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func digestOf(
	content string,
) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func TestHandler_Execute_CutOff_TheNextRunGoesOn(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		checksum string
		wantErr  error
		left     []string
	}{
		{name: "and puts the whole in place", checksum: digestOf(release), left: []string{"tool"}},
		{name: "and throws a wrong one away", checksum: digestOf("another"), wantErr: stepdownload.ErrChecksumMismatch},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			url, ranges := releaseCutOffOnce(t)
			dir := t.TempDir()
			dst := filepath.Join(dir, "tool")
			step := domainstep.NewFetchStep("fetch", url, "tool", tc.checksum, "", true)
			req := wizstep.Request{WorkDir: dir, OSArch: domain.OSLinuxAMD64}
			require.Error(t, stepdownload.NewHandler(fns.NewLine()).Execute(context.Background(), req, step))
			require.NoFileExists(t, dst)
			require.Len(t, namesIn(t, dir), 2)

			err := stepdownload.NewHandler(fns.NewLine()).Execute(context.Background(), req, step)

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, []string{"", "bytes=5-"}, *ranges)
			assert.Equal(t, tc.left, namesIn(t, dir))
		})
	}
}

func TestHandler_Sweep_LeavesNoHalfOfTheRunsFetches(
	t *testing.T,
) {
	url, _ := releaseCutOffOnce(t)
	dir := t.TempDir()
	req := wizstep.Request{WorkDir: dir, OSArch: domain.OSLinuxAMD64}
	h := stepdownload.NewHandler(fns.NewLine())
	require.Error(t, h.Execute(context.Background(), req, domainstep.NewFetchStep("fetch", url, "tool-v1", "", "", true)))
	next := domainstep.NewFetchStep("fetch", url, "tool-v2", "", "", true)
	require.NoError(t, h.Execute(context.Background(), req, next))

	h.Sweep(req, []domainstep.Step{domainstep.NewRunStep("run", "true", false, "", true), next})

	assert.Equal(t, []string{"tool-v2"}, namesIn(t, dir))
}
