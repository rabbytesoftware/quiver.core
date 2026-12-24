package repofile_test

import (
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
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers/internal/repofile"
)

const (
	plenty       = 64 << 20
	little       = 512 << 10
	otherContent = 1 << 20
)

var signature = &object.Signature{Name: "test", Email: "test@example.org"}

func repository(
	t *testing.T,
	config string,
) string {
	t.Helper()
	dir := t.TempDir()
	repo, err := gogit.PlainInit(dir, false)
	require.NoError(t, err)
	appendTo(t, filepath.Join(dir, ".git", "config"), config)

	noise := make([]byte, otherContent)
	chacha := rand.NewChaCha8([32]byte{})
	_, err = chacha.Read(noise)
	require.NoError(t, err)
	released := commit(t, repo, dir, map[string]string{
		"arrow.yaml":      "released",
		"tools/deep.yaml": "nested",
		"assets/large":    string(noise),
	})
	_, err = repo.CreateTag("v1.0.0", released, &gogit.CreateTagOptions{Tagger: signature, Message: "annotated"})
	require.NoError(t, err)
	_, err = repo.CreateTag("light", released, nil)
	require.NoError(t, err)
	commit(t, repo, dir, map[string]string{"arrow.yaml": "newest"})
	return serve(t, dir)
}

func serve(
	t *testing.T,
	dir string,
) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git CLI not installed")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /info/refs", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		_, _ = io.WriteString(w, "001e# service=git-upload-pack\n0000")
		uploadPack(w, r, exec.Command(git, "upload-pack", "--stateless-rpc", "--advertise-refs", dir))
	})
	mux.HandleFunc("POST /git-upload-pack", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		uploadPack(w, r, exec.Command(git, "upload-pack", "--stateless-rpc", dir))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

func uploadPack(
	w io.Writer,
	r *http.Request,
	serving *exec.Cmd,
) {
	serving.Stdin = r.Body
	serving.Stdout = w
	_ = serving.Run()
}

func commit(
	t *testing.T,
	repo *gogit.Repository,
	dir string,
	files map[string]string,
) plumbing.Hash {
	t.Helper()
	tree, err := repo.Worktree()
	require.NoError(t, err)
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		_, err = tree.Add(name)
		require.NoError(t, err)
	}
	made, err := tree.Commit("change", &gogit.CommitOptions{Author: signature})
	require.NoError(t, err)
	return made
}

func appendTo(
	t *testing.T,
	path string,
	content string,
) {
	t.Helper()
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, append(before, content...), 0o600))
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

func TestRepoFile_Read(
	t *testing.T,
) {
	const servesFiles = "[uploadpack]\n\tallowFilter = true\n\tallowAnySHA1InWant = true\n"
	const servesAll = ""
	testCases := []struct {
		name   string
		config string
		limit  int64
		ref    string
		paths  []string
		want   string
		at     string
		err    error
	}{
		{name: "no ref is the head", limit: plenty, paths: []string{"arrow.yaml"}, want: "newest", at: "arrow.yaml"},
		{name: "a branch", limit: plenty, ref: "master", paths: []string{"arrow.yaml"}, want: "newest", at: "arrow.yaml"},
		{name: "an annotated tag", limit: plenty, ref: "v1.0.0", paths: []string{"arrow.yaml"}, want: "released", at: "arrow.yaml"},
		{name: "a light tag", limit: plenty, ref: "light", paths: []string{"arrow.yaml"}, want: "released", at: "arrow.yaml"},
		{name: "the first path there is", limit: plenty, paths: []string{"ARROW.md", "tools/deep.yaml", "arrow.yaml"}, want: "nested", at: "tools/deep.yaml"},
		{name: "one file of a large repository", config: servesFiles, limit: little, ref: "v1.0.0", paths: []string{"ARROW.md", "arrow.yaml"}, want: "released", at: "arrow.yaml"},
		{name: "a server that serves no single files", config: servesAll, limit: little, paths: []string{"arrow.yaml"}, err: repofile.ErrTooLarge},
		{name: "no such file", config: servesFiles, limit: plenty, paths: []string{"ARROW.md", "tools"}, err: repofile.ErrNoFile},
		{name: "no such ref", limit: plenty, ref: "v9", paths: []string{"arrow.yaml"}, err: repofile.ErrNoRef},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			folder := t.TempDir()

			content, path, err := repofile.New(folder, tc.limit, 1).
				Read(context.Background(), repository(t, tc.config), tc.ref, tc.paths, time.Hour)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, string(content))
			assert.Equal(t, tc.at, path)
			assertEmpty(t, folder)
		})
	}
}

func TestRepoFile_Read_WhoComesWhileAllAreBusyWaits(
	t *testing.T,
) {
	asked := make(chan struct{}, 10)
	server := httptest.NewServer(http.HandlerFunc(func(
		_ http.ResponseWriter,
		r *http.Request,
	) {
		asked <- struct{}{}
		<-r.Context().Done()
	}))
	defer server.Close()
	folder := t.TempDir()
	files := repofile.New(folder, plenty, 1)
	working, stop := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() {
		_, _, err := files.Read(working, server.URL, "", []string{"arrow.yaml"}, time.Hour)
		first <- err
	}()
	<-asked

	left, leave := context.WithCancel(context.Background())
	leave()
	_, _, err := files.Read(left, server.URL, "", []string{"arrow.yaml"}, time.Hour)

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, asked, "the second never reached the host")
	stop()
	require.ErrorIs(t, <-first, context.Canceled)
	assertEmpty(t, folder)
}

func TestRepoFile_Read_NoRoom(
	t *testing.T,
) {
	missing := filepath.Join(t.TempDir(), "gone")

	_, _, err := repofile.New(missing, plenty, 1).Read(context.Background(), "http://127.0.0.1:1/r", "", nil, time.Hour)

	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestRepoFile_Read_EndsWithItsTime(
	t *testing.T,
) {
	server := httptest.NewServer(http.HandlerFunc(func(
		_ http.ResponseWriter,
		r *http.Request,
	) {
		<-r.Context().Done()
	}))
	defer server.Close()
	folder := t.TempDir()

	_, _, err := repofile.New(folder, plenty, 1).
		Read(context.Background(), server.URL, "", []string{"arrow.yaml"}, time.Nanosecond)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assertEmpty(t, folder)
}
