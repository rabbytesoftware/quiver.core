package resolvers

import (
	"bytes"
	"context"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const servedFiles = 1 << 20

func TestGitFetcher_CanResolve_AnyHost(
	t *testing.T,
) {
	fetcher := NewGit(t.TempDir())

	assert.True(t, fetcher.CanResolve("github.com/user/repo"))
	assert.True(t, fetcher.CanResolve("unknown.example.com/user/repo"))
}

func writeFile(
	t *testing.T,
	dir string,
	name string,
	content []byte,
) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, content, 0o600))
}

func noise(
	t *testing.T,
) []byte {
	t.Helper()
	content := make([]byte, servedFiles)
	_, err := rand.NewChaCha8([32]byte{}).Read(content)
	require.NoError(t, err)
	return content
}

func link(
	t *testing.T,
	dir string,
	name string,
	target string,
) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "target")
	require.NoError(t, os.WriteFile(path, []byte(target), 0o600))
	blob := gitCLI(t, dir, "hash-object", "-w", "--no-filters", path)
	gitCLI(t, dir, "update-index", "--add", "--cacheinfo", "120000,"+blob+","+name)
}

func served(
	t *testing.T,
) (url, first string) {
	t.Helper()
	requireGit(t)
	dir := t.TempDir()
	gitCLI(t, dir, "init", "-q", "-b", "main")
	gitCLI(t, dir, "config", "uploadpack.allowReachableSHA1InWant", "true")
	writeFile(t, dir, "arrow.yaml", []byte("released"))
	writeFile(t, dir, "tools/deep.yaml", []byte("nested"))
	writeFile(t, dir, "assets/noise", noise(t))
	writeFile(t, dir, "large.yaml", bytes.Repeat([]byte("0"), manifestLimit+1))
	gitCLI(t, dir, "add", ".")
	link(t, dir, "ARROW.md", "tools/deep.yaml")
	link(t, dir, "tools/up.yaml", "../ARROW.md")
	link(t, dir, "circle", "circle")
	link(t, dir, "out", "../../etc/passwd")
	link(t, dir, "absolute", "/arrow.yaml")
	gitCLI(t, dir, "update-index", "--add", "--cacheinfo", "160000,1111111111111111111111111111111111111111,module")
	gitCLI(t, dir, "commit", "-q", "-m", "one")
	gitCLI(t, dir, "tag", "-a", "v1.0.0", "-m", "annotated")
	gitCLI(t, dir, "tag", "light")
	first = gitCLI(t, dir, "rev-parse", "HEAD")
	writeFile(t, dir, "arrow.yaml", []byte("newest"))
	gitCLI(t, dir, "add", "arrow.yaml")
	gitCLI(t, dir, "commit", "-q", "-m", "two")
	gitCLI(t, dir, "tag", "twice", first)
	gitCLI(t, dir, "branch", "twice")
	return serveRepository(t, dir), first
}

func serveRepository(
	t *testing.T,
	dir string,
) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /info/refs", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		_, _ = io.WriteString(w, "001e# service=git-upload-pack\n0000")
		uploadPack(w, r.Body, "--advertise-refs", dir)
	})
	mux.HandleFunc("POST /git-upload-pack", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		uploadPack(w, r.Body, dir)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

func uploadPack(
	w io.Writer,
	wanted io.Reader,
	args ...string,
) {
	serving := exec.Command("git", append([]string{"upload-pack", "--stateless-rpc"}, args...)...)
	serving.Stdin = wanted
	serving.Stdout = w
	_ = serving.Run()
}

func assertEmpty(
	t *testing.T,
	folder string,
) {
	t.Helper()
	left, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestGitFetcher_FetchFile(
	t *testing.T,
) {
	url, first := served(t)
	testCases := []struct {
		name  string
		ref   string
		limit int64
		paths []string
		want  string
		at    string
		err   error
	}{
		{name: "no ref is the head", limit: repositoryLimit, paths: []string{"arrow.yaml"}, want: "newest", at: "arrow.yaml"},
		{name: "an annotated tag", ref: "v1.0.0", limit: repositoryLimit, paths: []string{"arrow.yaml"}, want: "released", at: "arrow.yaml"},
		{name: "a light tag", ref: "light", limit: repositoryLimit, paths: []string{"arrow.yaml"}, want: "released", at: "arrow.yaml"},
		{name: "a branch", ref: "main", limit: repositoryLimit, paths: []string{"arrow.yaml"}, want: "newest", at: "arrow.yaml"},
		{name: "a tag before a branch", ref: "twice", limit: repositoryLimit, paths: []string{"arrow.yaml"}, want: "released", at: "arrow.yaml"},
		{name: "a commit", ref: first, limit: repositoryLimit, paths: []string{"arrow.yaml"}, want: "released", at: "arrow.yaml"},
		{name: "the first name that is there", limit: repositoryLimit, paths: []string{"gone.md", "tools", "module", "arrow.yaml/deeper", "tools/deep.yaml"}, want: "nested", at: "tools/deep.yaml"},
		{name: "a link", limit: repositoryLimit, paths: []string{"ARROW.md", "arrow.yaml"}, want: "nested", at: "ARROW.md"},
		{name: "a link through a link", limit: repositoryLimit, paths: []string{"tools/up.yaml"}, want: "nested", at: "tools/up.yaml"},
		{name: "links that lead to no file", limit: repositoryLimit, paths: []string{"circle", "out", "absolute"}, err: ErrNotFound},
		{name: "no such file", limit: repositoryLimit, paths: []string{"gone.md"}, err: ErrNotFound},
		{name: "a manifest over its limit", limit: repositoryLimit, paths: []string{"large.yaml", "arrow.yaml"}, at: "large.yaml", err: ErrManifestTooLarge},
		{name: "a repository over its limit", limit: servedFiles / 2, paths: []string{"arrow.yaml"}, err: ErrRepositoryTooLarge},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			t.Parallel()
			folder := t.TempDir()

			content, path, err := (&gitFetcher{folder: folder, limit: tc.limit, unpacked: unpackedLimit}).
				fetchFile(context.Background(), url, tc.ref, tc.paths)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, string(content))
			assert.Equal(t, tc.at, path)
			assertEmpty(t, folder)
		})
	}
}

func TestGitFetcher_Fetch_EndsWithItsTime(
	t *testing.T,
) {
	folder := t.TempDir()

	_, _, err := NewGit(folder).Fetch(
		context.Background(), "127.0.0.1:1/user/repo", []string{"ARROW.md"}, 0,
	)

	require.ErrorIs(t, err, ErrFetchFailed)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assertEmpty(t, folder)
}

func TestGitFetcher_Fetch_Failures(
	t *testing.T,
) {
	folder := t.TempDir()
	testCases := []struct {
		name      string
		folder    string
		namespace domain.Namespace
		want      error
	}{
		{name: "nobody there", folder: folder, namespace: "127.0.0.1:1/user/repo", want: ErrFetchFailed},
		{name: "a ref that can't be one", folder: folder, namespace: "127.0.0.1:1/user/repo@a:b", want: ErrFetchFailed},
		{name: "no folder to clone into", folder: filepath.Join(folder, "gone"), namespace: "127.0.0.1:1/user/repo", want: os.ErrNotExist},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			_, _, err := NewGit(tc.folder).Fetch(context.Background(), tc.namespace, []string{"ARROW.md"}, time.Hour)

			require.ErrorIs(t, err, tc.want)
			assert.NotErrorIs(t, err, ErrNotFound)
			assertEmpty(t, folder)
		})
	}
}

func TestWrapFetchErr(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		err     error
		want    error
		wantNot error
	}{
		{name: "no file is absence", err: ErrNotFound, want: ErrNotFound, wantNot: ErrFetchFailed},
		{name: "no repository is absence", err: transport.ErrRepositoryNotFound, want: ErrNotFound, wantNot: ErrFetchFailed},
		{name: "a repository that is too large", err: ErrRepositoryTooLarge, want: ErrFetchFailed, wantNot: ErrNotFound},
		{name: "a ref nobody serves", err: gogit.NoMatchingRefSpecError{}, want: ErrFetchFailed, wantNot: ErrNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			err := wrapFetchErr(tc.err, "https://example.org/user/repo")

			require.ErrorIs(t, err, tc.want)
			require.ErrorIs(t, err, tc.err)
			assert.NotErrorIs(t, err, tc.wantNot)
		})
	}
}
