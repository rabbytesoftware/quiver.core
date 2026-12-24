//go:build integration

package kit

import (
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/memfs"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/stretchr/testify/require"
)

const steadyTag = "v1"

func buildSteadyRepo(
	t *testing.T,
	manifest []byte,
) *memory.Storage {
	t.Helper()
	storer := memory.NewStorage()
	repo, err := gogit.Init(storer, memfs.New())
	require.NoError(t, err)
	tree, err := repo.Worktree()
	require.NoError(t, err)
	commitFile(t, tree, "arrow.yaml", manifest)
	author := &object.Signature{Name: "test", Email: "test@test.com", When: time.Unix(0, 0)}
	hash, err := tree.Commit(steadyTag, &gogit.CommitOptions{Author: author})
	require.NoError(t, err)
	createTag(t, repo, steadyTag, hash)
	return storer
}

func SteadyCommit(
	t *testing.T,
	manifest string,
) string {
	t.Helper()
	repo, err := gogit.Open(buildSteadyRepo(t, []byte(manifest)), memfs.New())
	require.NoError(t, err)
	hash, err := repo.ResolveRevision(plumbing.Revision(steadyTag))
	require.NoError(t, err)
	return hash.String()
}
