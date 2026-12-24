package download_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
)

func TestClaimHolding_ARebuiltReleaseAtTheSameAddress_IsFetchedAgain(
	t *testing.T,
) {
	old, rebuilt := []byte("the old build"), []byte("the new build")
	sums := func(content []byte) []byte { return []byte(digestOf(content) + "  tool\n") }
	testCases := []struct {
		name     string
		checksum func(url string) string
		wantAsks int
	}{
		{"no checksum", func(string) string { return "" }, 2},
		{"a published list", func(url string) string { return "sha256sums:" + url + "/sums" }, 2},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server, url := newMirror(t, map[string][]byte{"/tool": old, "/sums": sums(old)})
			req := aheadRequest(t, nil)
			s := fetchStep(url+"/tool", "tool", tc.checksum(url))
			require.NoError(t, stepdownload.ClaimHolding(req.Holding, "job-1 c1"))
			fetchAll(t, req, s)

			server.put("/tool", rebuilt)
			server.put("/sums", sums(rebuilt))
			require.NoError(t, stepdownload.ClaimHolding(req.Holding, "job-2 c2"))
			fetchAll(t, req, s)
			require.NoError(t, newTestHandler().Execute(t.Context(), req, s))

			got, err := os.ReadFile(filepath.Join(req.WorkDir, "tool"))
			require.NoError(t, err)
			assert.Equal(t, string(rebuilt), string(got))
			assert.Equal(t, tc.wantAsks, server.asksOf("/tool"))
		})
	}
}

func TestClaimHolding_ALiteralDigest_CountsAgainAfterACheck(
	t *testing.T,
) {
	content := []byte("the release")
	testCases := []struct {
		name     string
		change   []byte
		wantAsks int
	}{
		{"the same file", content, 1},
		{"a damaged file", []byte("the damaged"), 2},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server, url := newMirror(t, map[string][]byte{"/tool": content})
			s := fetchStep(url+"/tool", "tool", "sha256:"+digestOf(content))
			req := aheadRequest(t, nil)
			require.NoError(t, stepdownload.ClaimHolding(req.Holding, "job-1 c1"))
			fetchAll(t, req, s)
			require.NoError(t, os.WriteFile(heldPath(t, req.Holding), tc.change, 0o600))

			require.NoError(t, stepdownload.ClaimHolding(req.Holding, "job-2 c1"))
			fetchAll(t, req, s)
			require.NoError(t, newTestHandler().Execute(t.Context(), req, s))

			got, err := os.ReadFile(filepath.Join(req.WorkDir, "tool"))
			require.NoError(t, err)
			assert.Equal(t, string(content), string(got))
			assert.Equal(t, tc.wantAsks, server.asksOf("/tool"))
		})
	}
}

func TestClaimHolding_TheCheckOfAKeptFile_CanBeStoppedOrFail(
	t *testing.T,
) {
	content := []byte("the release")
	stopped, stop := context.WithCancel(t.Context())
	stop()
	testCases := []struct {
		name string
		ctx  context.Context
		hurt func(held string)
		want string
	}{
		{"stopped", stopped, func(string) {}, "context canceled"},
		{"its seal cannot be written", t.Context(), func(held string) {
			require.NoError(t, os.Remove(held+".seal"))
			require.NoError(t, os.Mkdir(held+".seal", 0o750))
		}, "seal a held file"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, url := newMirror(t, map[string][]byte{"/tool": content})
			s := fetchStep(url+"/tool", "tool", "sha256:"+digestOf(content))
			req := aheadRequest(t, nil)
			require.NoError(t, stepdownload.ClaimHolding(req.Holding, "job-1 c1"))
			fetchAll(t, req, s)
			tc.hurt(heldPath(t, req.Holding))
			require.NoError(t, stepdownload.ClaimHolding(req.Holding, "job-2 c1"))

			err := stepdownload.FetchAhead(tc.ctx, req, []domainstep.Step{s}, ignoreProgress)

			assert.ErrorContains(t, err, tc.want)
		})
	}
}

func heldPath(
	t *testing.T,
	folder string,
) string {
	t.Helper()
	seals, err := filepath.Glob(filepath.Join(folder, "*.seal"))
	require.NoError(t, err)
	require.Len(t, seals, 1)
	return strings.TrimSuffix(seals[0], ".seal")
}

func TestClaimHolding_TheSameJobAgain_KeepsWhatItFetched(
	t *testing.T,
) {
	server, url := newMirror(t, map[string][]byte{"/tool": []byte("tool")})
	req := aheadRequest(t, nil)
	s := fetchStep(url+"/tool", "tool", "")
	for range 2 {
		require.NoError(t, stepdownload.ClaimHolding(req.Holding, "job-1 c1"))
		fetchAll(t, req, s)
	}

	assert.Equal(t, 1, server.asksOf("/tool"))
}

func TestClaimHolding_Fails(
	t *testing.T,
) {
	taken := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(taken, nil, 0o600))
	require.ErrorContains(t, stepdownload.ClaimHolding(taken, "job"), "claim the holding folder")

	blocked := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(blocked, "owner"), 0o750))
	require.ErrorContains(t, stepdownload.ClaimHolding(blocked, "job"), "claim the holding folder")
}

func TestClearHolding_RemovesOnlyWhatItCanHaveMade(
	t *testing.T,
) {
	_, url := newMirror(t, map[string][]byte{"/tool": []byte("tool")})
	req := aheadRequest(t, nil)
	require.NoError(t, stepdownload.ClaimHolding(req.Holding, "job-1 c1"))
	fetchAll(t, req, fetchStep(url+"/tool", "tool", ""))
	half := filepath.Join(req.Holding, strings.Repeat("a", 64)+".part")
	require.NoError(t, os.WriteFile(half, nil, 0o600))
	require.NoError(t, os.WriteFile(half+".mark", nil, 0o600))
	foreign := filepath.Join(req.Holding, "notes.txt")
	require.NoError(t, os.WriteFile(foreign, nil, 0o600))

	require.NoError(t, stepdownload.ClearHolding(req.Holding))
	assert.Equal(t, []string{"notes.txt", "owner"}, heldNames(t, req))

	require.NoError(t, os.Remove(foreign))
	require.NoError(t, stepdownload.ClearHolding(req.Holding))
	assert.NoDirExists(t, req.Holding)
	require.NoError(t, stepdownload.ClearHolding(req.Holding), "there is nothing left")
}

func TestClearHolding_NeverFollowsALink(
	t *testing.T,
) {
	elsewhere := t.TempDir()
	kept := filepath.Join(elsewhere, "owner")
	require.NoError(t, os.WriteFile(kept, nil, 0o600))
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(elsewhere, link))

	require.NoError(t, stepdownload.ClearHolding(link))

	assert.FileExists(t, kept)
}
