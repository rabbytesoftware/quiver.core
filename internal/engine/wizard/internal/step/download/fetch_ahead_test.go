package download_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
)

type mirror struct {
	mu    sync.Mutex
	files map[string][]byte
	asked []string
}

func newMirror(
	t *testing.T,
	files map[string][]byte,
) (*mirror, string) {
	t.Helper()
	m := &mirror{files: files}
	server := httptest.NewServer(m)
	t.Cleanup(server.Close)
	return m, server.URL
}

func (m *mirror) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	m.mu.Lock()
	defer m.mu.Unlock()
	content, ok := m.files[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet {
		m.asked = append(m.asked, r.URL.Path)
	}
	w.Header().Set("ETag", strconv.Quote(digestOf(content)))
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
}

func (m *mirror) put(
	path string,
	content []byte,
) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[path] = content
}

func (m *mirror) asksOf(
	path string,
) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(slices.DeleteFunc(slices.Clone(m.asked), func(asked string) bool { return asked != path }))
}

func digestOf(
	content []byte,
) string {
	digest := sha256.Sum256(content)
	return hex.EncodeToString(digest[:])
}

func aheadRequest(
	t *testing.T,
	vars map[string]string,
) wizstep.Request {
	t.Helper()
	return wizstep.Request{
		WorkDir: t.TempDir(),
		Vars:    vars,
		OSArch:  domain.CurrentOS(),
		Holding: filepath.Join(t.TempDir(), "held"),
	}
}

func fetchStep(
	url string,
	to string,
	checksum string,
) domainstep.FetchStep {
	return domainstep.NewFetchStep("fetch", url, to, checksum, "", true)
}

func fetchAll(
	t *testing.T,
	req wizstep.Request,
	steps ...domainstep.Step,
) []downloadjob.Progress {
	t.Helper()
	var reported []downloadjob.Progress
	err := stepdownload.FetchAhead(t.Context(), req, steps, func(progress downloadjob.Progress) {
		reported = append(reported, progress)
	})
	require.NoError(t, err)
	return reported
}

func ignoreProgress(
	downloadjob.Progress,
) {
}

func heldNames(
	t *testing.T,
	req wizstep.Request,
) []string {
	t.Helper()
	entries, err := os.ReadDir(req.Holding)
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestFetchAhead_TheStepTakesWhatWasFetched_ForEveryFetchForm(
	t *testing.T,
) {
	content := []byte("the release")
	digest := digestOf(content)
	server, url := newMirror(t, map[string][]byte{
		"/v1.2.0/tool.tgz": content,
		"/SHA256SUMS":      fmt.Appendf(nil, "%s  tool.tgz\n%s *other.tgz\n", digest, digest),
	})
	vars := map[string]string{"REF": "v1.2.0", "SUM": digest, "acme/lib.VERSION": "v1.2.0"}
	here := domain.CurrentOS().String()
	overridden := fetchStep(url+"/nowhere", "nowhere", "bad")
	overridden.URL.OSArch = map[string]string{here: url + "/${REF}/tool.tgz"}
	overridden.To.OSArch = map[string]string{here: "tool.tgz"}
	overridden.Checksum.OSArch = map[string]string{here: digest}
	testCases := []struct {
		name string
		step domainstep.FetchStep
	}{
		{"no checksum", fetchStep(url+"/v1.2.0/tool.tgz", "tool.tgz", "")},
		{"a bare digest", fetchStep(url+"/v1.2.0/tool.tgz", "tool.tgz", digest)},
		{"a tagged digest", fetchStep(url+"/v1.2.0/tool.tgz", "tool.tgz", "sha256:"+digest)},
		{"a published list", fetchStep(url+"/v1.2.0/tool.tgz", "tool.tgz", "sha256sums:"+url+"/SHA256SUMS")},
		{"a named entry of a list", fetchStep(url+"/v1.2.0/tool.tgz", "tool.tgz", "sha256sums:"+url+"/SHA256SUMS#other.tgz")},
		{"variables", fetchStep(url+"/${REF}/tool.tgz", "./${REF}.tgz", "sha256:${SUM}")},
		{"a value a dependency exports", fetchStep(url+"/${acme/lib.VERSION}/tool.tgz", "tool.tgz", "")},
		{"a value for this platform", overridden},
		{"a time limit", domainstep.NewFetchStep("fetch", url+"/v1.2.0/tool.tgz", "tool.tgz", digest, "5m", true)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := aheadRequest(t, vars)
			before := server.asksOf("/v1.2.0/tool.tgz")

			fetchAll(t, req, tc.step)
			require.NoError(t, newTestHandler().Execute(t.Context(), req, tc.step))

			got, err := os.ReadFile(req.ResolvePath(tc.step.To.Resolve(here)))
			require.NoError(t, err)
			assert.Equal(t, content, got)
			assert.Equal(t, before+1, server.asksOf("/v1.2.0/tool.tgz"))
		})
	}
}

func TestFetchAhead_TwoStepsOfTheSameFile_ShareIt(
	t *testing.T,
) {
	server, url := newMirror(t, map[string][]byte{"/tool": []byte("tool")})
	req := aheadRequest(t, nil)
	steps := []domainstep.FetchStep{fetchStep(url+"/tool", "one", ""), fetchStep(url+"/tool", "two", "")}

	reported := fetchAll(t, req, steps[0], steps[1])
	for _, s := range steps {
		require.NoError(t, newTestHandler().Execute(t.Context(), req, s))
		got, err := os.ReadFile(filepath.Join(req.WorkDir, s.To.Default))
		require.NoError(t, err)
		assert.Equal(t, "tool", string(got))
	}

	assert.Equal(t, 1, server.asksOf("/tool"))
	size := int64(len("tool"))
	assert.Equal(t, downloadjob.Progress{Files: 1, Received: size, Total: &size}, reported[len(reported)-1])
}

func TestHandler_Execute_HeldFileChangedByAnEarlierStep_DownloadsAgain(
	t *testing.T,
) {
	server, url := newMirror(t, map[string][]byte{"/tool": []byte("tool")})
	req := aheadRequest(t, nil)
	first, second := fetchStep(url+"/tool", "one", ""), fetchStep(url+"/tool", "two", "")
	fetchAll(t, req, first, second)
	require.NoError(t, newTestHandler().Execute(t.Context(), req, first))
	placed, err := os.OpenFile(filepath.Join(req.WorkDir, "one"), os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = placed.WriteString(" changed")
	require.NoError(t, err)
	require.NoError(t, placed.Close())

	require.NoError(t, newTestHandler().Execute(t.Context(), req, second))

	got, err := os.ReadFile(filepath.Join(req.WorkDir, "two"))
	require.NoError(t, err)
	assert.Equal(t, "tool", string(got))
	assert.Equal(t, 2, server.asksOf("/tool")-1, "the second step asks for the size and the file")
}

func TestFetchAhead_LeavesToTheStepWhatItCannotKnow(
	t *testing.T,
) {
	_, url := newMirror(t, map[string][]byte{"/tool": []byte("tool")})
	testCases := []struct {
		name string
		step domainstep.Step
	}{
		{"an address that needs a dependency", fetchStep(url+"/${acme/lib.VERSION}", "tool", "")},
		{"a checksum that needs a dependency", fetchStep(url+"/tool", "tool", "${acme/lib.SUM}")},
		{"a checksum that came out empty", fetchStep(url+"/tool", "tool", "${EMPTY}")},
		{"an address of another kind", fetchStep("file:///etc/hosts", "tool", "")},
		{"a time limit that is not one", domainstep.NewFetchStep("fetch", url+"/tool", "tool", "", "soon", true)},
		{"a step that runs a command", domainstep.NewRunStep("run", "curl "+url+"/tool", false, "", true)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := aheadRequest(t, map[string]string{"EMPTY": ""})

			size, err := stepdownload.SizeAhead(t.Context(), req, []domainstep.Step{tc.step})
			require.NoError(t, err)
			reported := fetchAll(t, req, tc.step)

			none := int64(0)
			assert.Equal(t, downloadjob.Size{Total: &none}, size)
			assert.Empty(t, reported)
			assert.Empty(t, heldNames(t, req))
		})
	}
}

func TestFetchAhead_ChecksumMismatch_NamesTheAddressAndForgetsTheFile(
	t *testing.T,
) {
	server, url := newMirror(t, map[string][]byte{"/tool": []byte("tampered")})
	req := aheadRequest(t, nil)
	s := fetchStep(url+"/tool", "tool", digestOf([]byte("tool")))

	err := stepdownload.FetchAhead(t.Context(), req, []domainstep.Step{s}, ignoreProgress)

	require.ErrorIs(t, err, stepdownload.ErrChecksumMismatch)
	var failed *stepdownload.FetchError
	require.ErrorAs(t, err, &failed)
	assert.Equal(t, url+"/tool", failed.URL)
	assert.Equal(t, failed.Err.Error(), failed.Error())
	assert.Empty(t, heldNames(t, req))

	server.put("/tool", []byte("tool"))
	fetchAll(t, req, s)
	require.NoError(t, newTestHandler().Execute(t.Context(), req, s))
}

func TestFetchAhead_AFileItsStepCanDoWithout_DoesNotFailTheJob(
	t *testing.T,
) {
	_, url := newMirror(t, map[string][]byte{"/tool": []byte("tool")})
	req := aheadRequest(t, nil)
	optional := domainstep.NewFetchStep("extra", url+"/gone", "gone", "", "", false)

	fetchAll(t, req, optional, fetchStep(url+"/tool", "tool", ""))
	assert.Len(t, heldNames(t, req), 2, "the file and its seal")

	err := stepdownload.FetchAhead(t.Context(), req, []domainstep.Step{optional, fetchStep(url+"/gone", "gone", "")}, ignoreProgress)
	require.ErrorContains(t, err, "HTTP 404")
}

func TestFetchAhead_Stopped_EvenAnOptionalFileStopsIt(
	t *testing.T,
) {
	_, url := newMirror(t, map[string][]byte{"/tool": []byte("tool")})
	ctx, stop := context.WithCancel(t.Context())
	stop()

	err := stepdownload.FetchAhead(ctx, aheadRequest(t, nil),
		[]domainstep.Step{domainstep.NewFetchStep("extra", url+"/tool", "tool", "", "", false)}, ignoreProgress)

	require.ErrorIs(t, err, context.Canceled)
}

func TestFetchAhead_Stopped_ContinuesFromItsPartialFile(
	t *testing.T,
) {
	content := bytes.Repeat([]byte("a"), 128*1024)
	half := len(content) / 2
	var ranges []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		w.Header().Set("ETag", `"1"`)
		if len(ranges) > 1 {
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		_, _ = w.Write(content[:half])
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	req := aheadRequest(t, nil)
	s := fetchStep(server.URL, "tool", digestOf(content))
	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	err := stepdownload.FetchAhead(ctx, req, []domainstep.Step{s}, func(progress downloadjob.Progress) {
		if progress.Received == int64(half) {
			stop()
		}
	})
	require.ErrorIs(t, err, context.Canceled)
	reported := fetchAll(t, req, s)

	size := int64(len(content))
	assert.Equal(t, []string{"", fmt.Sprintf("bytes=%d-", half)}, ranges)
	assert.Equal(t, downloadjob.Progress{Files: 1, Received: int64(half), Total: &size}, reported[0])
	assert.Equal(t, downloadjob.Progress{Files: 1, Received: size, Total: &size}, reported[len(reported)-1])
}

func TestFetchAhead_TimeLimitOfTheStep_EndsIt(
	t *testing.T,
) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	s := domainstep.NewFetchStep("fetch", server.URL, "tool", "", "20ms", true)

	err := stepdownload.FetchAhead(t.Context(), aheadRequest(t, nil), []domainstep.Step{s}, ignoreProgress)

	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestFetchAhead_HoldingFolderCannotBeMade(
	t *testing.T,
) {
	_, url := newMirror(t, map[string][]byte{"/tool": []byte("tool")})
	req := aheadRequest(t, nil)
	require.NoError(t, os.WriteFile(req.Holding, nil, 0o600))

	err := stepdownload.FetchAhead(t.Context(), req, []domainstep.Step{fetchStep(url+"/tool", "tool", "")}, ignoreProgress)

	var refused *fs.PathError
	require.ErrorAs(t, err, &refused)
}

func TestSizeAhead_CountsWhatIsHeldAndWhatIsMissing(
	t *testing.T,
) {
	_, url := newMirror(t, map[string][]byte{"/one": []byte("one"), "/three": []byte("three")})
	req := aheadRequest(t, nil)
	one, three := fetchStep(url+"/one", "one", ""), fetchStep(url+"/three", "three", "")
	fetchAll(t, req, one)

	size, err := stepdownload.SizeAhead(t.Context(), req, []domainstep.Step{one, three})
	require.NoError(t, err)
	both := int64(len("onethree"))
	assert.Equal(t, downloadjob.Size{Files: 2, Held: int64(len("one")), Total: &both}, size)

	size, err = stepdownload.SizeAhead(t.Context(), req, []domainstep.Step{one, fetchStep(url+"/gone", "gone", "")})
	require.NoError(t, err)
	assert.Equal(t, downloadjob.Size{Files: 2, Held: int64(len("one"))}, size)
}

func TestSizeAhead_Stopped(
	t *testing.T,
) {
	_, url := newMirror(t, map[string][]byte{"/one": []byte("one")})
	ctx, stop := context.WithCancel(t.Context())
	stop()

	_, err := stepdownload.SizeAhead(ctx, aheadRequest(t, nil), []domainstep.Step{fetchStep(url+"/one", "one", "")})

	require.ErrorIs(t, err, context.Canceled)
}
