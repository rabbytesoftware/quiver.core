package mocks_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const callers = 8

func atOnce(
	call func(),
) {
	var calling sync.WaitGroup
	for range callers {
		calling.Go(call)
	}
	calling.Wait()
}

func TestManifold_CountsCallsMadeAtOnce(
	t *testing.T,
) {
	m := &mocks.Manifold{}

	atOnce(func() {
		_, _ = m.Snapshot(t.Context(), "github.com/acme/a")
		_, _ = m.FreshSnapshot(t.Context(), "github.com/acme/a")
		_, _, _, _ = m.ResolveArrow(t.Context(), "github.com/acme/a")
	})

	assert.Equal(t, callers, m.SnapshotCalls())
	assert.Equal(t, callers, m.FreshSnapshotCalls())
	assert.Equal(t, callers, m.ResolveArrowCalls())
}

func TestVault_RecordsCallsMadeAtOnce(
	t *testing.T,
) {
	v := &mocks.Vault{}

	atOnce(func() {
		_ = v.PutArrow(t.Context(), "github.com/acme/a", vault.ManifestFile{})
		_ = v.PutArrowNotFound(t.Context(), "github.com/acme/a", "c1")
		_ = v.DeleteArrow(t.Context(), "github.com/acme/a")
		_, _ = v.WorkDir(t.Context(), "github.com/acme/a")
		_, _ = v.PutCollection(t.Context(), "github.com/acme/a", nil)
		_, _ = v.ListCachedCollections(t.Context())
		_, _ = v.SearchArrows(t.Context(), vault.IndexQuery{})
		_, _ = v.Usage(t.Context(), "github.com/acme/a")
		_ = v.ForgetArrow(t.Context(), "github.com/acme/a")
		_ = v.MoveWorkDir(t.Context(), "github.com/acme/a", "github.com/acme/b")
		_ = v.Close()
	})

	assert.Equal(t, callers, v.PutArrowCalls)
	assert.Len(t, v.PutArrowFiles, callers)
	assert.Len(t, v.ArrowOps, 2*callers)
	assert.Equal(t, callers, v.PutArrowNotFoundCalls)
	assert.Equal(t, callers, v.DeleteArrowCalls)
	assert.Len(t, v.WorkDirNamespaces, callers)
	assert.Equal(t, callers, v.PutCollectionCalls)
	assert.Equal(t, callers, v.ListCachedCollectionsCalls)
	assert.Equal(t, callers, v.UsageCalls)
	assert.Equal(t, callers, v.ForgetArrowCalls)
	assert.Len(t, v.MovedWorkDirs, callers)
	assert.Equal(t, callers, v.CloseCalls)
}
