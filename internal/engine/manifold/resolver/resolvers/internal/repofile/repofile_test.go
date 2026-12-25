package repofile_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers/internal/repofile"
)

const (
	plenty     = 64 << 20
	little     = 512 << 10
	much       = 1 << 20
	fileLimit  = 64 << 10
	servesAny  = "[uploadpack]\n\tallowFilter = true\n\tallowAnySHA1InWant = true\n"
	refusesOne = servesAny + "# and refuses a file by its hash\n"
	servesAll  = ""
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

	released := commit(t, repo, dir, map[string]string{
		"arrow.yaml":      "released",
		"tools/deep.yaml": "nested",
		"assets/large":    noise(t),
		"assets/endless":  strings.Repeat("0", much),
	})
	_, err = repo.CreateTag("v1.0.0", released, &gogit.CreateTagOptions{Tagger: signature, Message: "annotated"})
	require.NoError(t, err)
	_, err = repo.CreateTag("light", released, nil)
	require.NoError(t, err)
	link(t, repo, "ARROW.md", "tools/deep.yaml")
	link(t, repo, "folder", "tools")
	link(t, repo, "tools/up.yaml", "../arrow.yaml")
	link(t, repo, "tools/through.yaml", "../folder/up.yaml")
	link(t, repo, "circle", "circle")
	link(t, repo, "out", "../../etc/passwd")
	link(t, repo, "absolute", "/etc/passwd")
	link(t, repo, "nowhere", "gone")
	link(t, repo, "itself", ".")
	commit(t, repo, dir, map[string]string{"arrow.yaml": "newest"})
	return serve(t, dir, config == refusesOne)
}

func noise(
	t *testing.T,
) string {
	t.Helper()
	content := make([]byte, much)
	_, err := rand.NewChaCha8([32]byte{}).Read(content)
	require.NoError(t, err)
	return string(content)
}

func link(
	t *testing.T,
	repo *gogit.Repository,
	name string,
	target string,
) {
	t.Helper()
	blob := repo.Storer.NewEncodedObject()
	blob.SetType(plumbing.BlobObject)
	writer, err := blob.Writer()
	require.NoError(t, err)
	_, err = io.WriteString(writer, target)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	hash, err := repo.Storer.SetEncodedObject(blob)
	require.NoError(t, err)

	staged, err := repo.Storer.Index()
	require.NoError(t, err)
	entry := staged.Add(name)
	entry.Hash, entry.Mode = hash, filemode.Symlink
	require.NoError(t, repo.Storer.SetIndex(staged))
}

func serve(
	t *testing.T,
	dir string,
	refusesFiles bool,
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
		uploadPack(w, r.Body, exec.Command(git, "upload-pack", "--stateless-rpc", "--advertise-refs", dir))
	})
	mux.HandleFunc("POST /git-upload-pack", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		wanted, err := io.ReadAll(r.Body)
		if err != nil || refusesFiles && !bytes.Contains(wanted, []byte("deepen")) {
			_, _ = io.WriteString(w, "0020ERR upload-pack: not our ref")
			return
		}
		uploadPack(w, bytes.NewReader(wanted), exec.Command(git, "upload-pack", "--stateless-rpc", dir))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

func uploadPack(
	w io.Writer,
	wanted io.Reader,
	serving *exec.Cmd,
) {
	serving.Stdin = wanted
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
		_, err := tree.Add(name)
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
	testCases := []struct {
		name   string
		limit  int64
		ref    string
		paths  []string
		want   string
		at     string
		err    error
		config string
	}{
		{name: "no ref is the head", limit: plenty, paths: []string{"arrow.yaml"}, want: "newest", at: "arrow.yaml"},
		{name: "a branch", limit: plenty, ref: "master", paths: []string{"arrow.yaml"}, want: "newest", at: "arrow.yaml"},
		{name: "an annotated tag", limit: plenty, ref: "v1.0.0", paths: []string{"arrow.yaml"}, want: "released", at: "arrow.yaml"},
		{name: "a light tag", limit: plenty, ref: "light", paths: []string{"arrow.yaml"}, want: "released", at: "arrow.yaml"},
		{name: "the first path there is", limit: plenty, paths: []string{"gone.md", "tools/deep.yaml", "arrow.yaml"}, want: "nested", at: "tools/deep.yaml"},
		{name: "one file of a large repository", config: servesAny, limit: little, ref: "v1.0.0", paths: []string{"ARROW.md", "arrow.yaml"}, want: "released", at: "arrow.yaml"},
		{name: "a server that offers no single files", config: servesAll, limit: little, paths: []string{"arrow.yaml"}, err: repofile.ErrTooLarge},
		{name: "a server that refuses the single file sends all", config: refusesOne, limit: plenty, paths: []string{"arrow.yaml"}, want: "newest", at: "arrow.yaml"},
		{name: "which has its limit too", config: refusesOne, limit: little, paths: []string{"arrow.yaml"}, err: repofile.ErrTooLarge},
		{name: "a file that is small only while it is packed", config: servesAny, limit: plenty, paths: []string{"assets/endless"}, err: repofile.ErrFileTooLarge},
		{name: "and larger than a repository may be", config: servesAny, limit: little, paths: []string{"assets/endless"}, err: repofile.ErrTooLarge},
		{name: "a link", config: servesAny, limit: plenty, paths: []string{"ARROW.md", "arrow.yaml"}, want: "nested", at: "ARROW.md"},
		{name: "a link on a server that sends all", limit: plenty, paths: []string{"ARROW.md"}, want: "nested", at: "ARROW.md"},
		{name: "a linked folder", config: servesAny, limit: plenty, paths: []string{"folder/deep.yaml"}, want: "nested", at: "folder/deep.yaml"},
		{name: "links through links", config: servesAny, limit: plenty, paths: []string{"folder/through.yaml"}, want: "newest", at: "folder/through.yaml"},
		{name: "links that lead to no file", config: servesAny, limit: plenty, paths: []string{"circle", "out", "absolute", "nowhere", "itself", "folder"}, err: repofile.ErrNoFile},
		{name: "no such file", config: servesAny, limit: plenty, paths: []string{"gone.md", "tools", "arrow.yaml/deeper"}, err: repofile.ErrNoFile},
		{name: "no such ref", limit: plenty, ref: "v9", paths: []string{"arrow.yaml"}, err: repofile.ErrNoRef},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			t.Parallel()
			folder := t.TempDir()
			limits := repofile.Limits{Repository: tc.limit, File: fileLimit, AtOnce: 1}

			content, path, err := repofile.New(folder, limits).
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
	host := installHeldHost(t)
	folder := t.TempDir()
	synctest.Test(t, func(
		t *testing.T,
	) {
		files := repofile.New(folder, repofile.Limits{Repository: plenty, File: fileLimit, AtOnce: 2})
		host.asked, host.letGo = make(chan struct{}, 3), make(chan struct{})
		var reading sync.WaitGroup
		for range 3 {
			startReading(t, files, &reading)
		}

		synctest.Wait()
		atFirst := len(host.asked)
		host.letGo <- struct{}{}
		synctest.Wait()
		afterOneLeft := len(host.asked)
		close(host.letGo)
		reading.Wait()

		assert.Equal(t, []int{2, 3}, []int{atFirst, afterOneLeft})
	})
}

func TestRepoFile_Read_WhoLeavesWhileWaitingIsNotServed(
	t *testing.T,
) {
	left, leave := context.WithCancel(context.Background())
	leave()
	files := repofile.New(t.TempDir(), repofile.Limits{})

	_, _, err := files.Read(left, "http://127.0.0.1:1/r", "", nil, time.Hour)

	assert.ErrorIs(t, err, context.Canceled)
}

func TestRepoFile_Read_NoRoom(
	t *testing.T,
) {
	missing := filepath.Join(t.TempDir(), "gone")

	_, _, err := repofile.New(missing, repofile.Limits{AtOnce: 1}).
		Read(context.Background(), "http://127.0.0.1:1/r", "", nil, time.Hour)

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

	_, _, err := repofile.New(folder, repofile.Limits{Repository: plenty, File: fileLimit, AtOnce: 1}).
		Read(context.Background(), server.URL, "", []string{"arrow.yaml"}, time.Nanosecond)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assertEmpty(t, folder)
}

var errHeldHost = errors.New("the held host has nothing")

type heldHost struct {
	transport.Transport
	transport.UploadPackSession
	asked chan struct{}
	letGo chan struct{}
}

func installHeldHost(
	t *testing.T,
) *heldHost {
	t.Helper()
	host := &heldHost{}
	client.InstallProtocol("held", host)
	t.Cleanup(func() { client.InstallProtocol("held", nil) })
	return host
}

func (h *heldHost) NewUploadPackSession(
	_ *transport.Endpoint,
	_ transport.AuthMethod,
) (transport.UploadPackSession, error) {
	return h, nil
}

func (h *heldHost) AdvertisedReferencesContext(
	_ context.Context,
) (*packp.AdvRefs, error) {
	h.asked <- struct{}{}
	<-h.letGo
	return nil, errHeldHost
}

func (h *heldHost) Close() error {
	return nil
}

func startReading(
	t *testing.T,
	files repofile.RepoFile,
	reading *sync.WaitGroup,
) {
	t.Helper()
	reading.Go(func() { readFromHeld(t, files) })
}

func readFromHeld(
	t *testing.T,
	files repofile.RepoFile,
) {
	t.Helper()
	_, _, err := files.Read(context.Background(), "held://host/repo", "", []string{"arrow.yaml"}, time.Hour)
	assert.ErrorIs(t, err, errHeldHost)
}
