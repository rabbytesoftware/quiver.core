package arrow_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const jiraRelease = `schema: arrow@v0
metadata: {name: jira}
extends: {arrow: github.com/char2cs/crowbar, type: extension}
targets:
  "*":
    lifecycle:
      install: [{type: run, command: "${PARENT_PATH}/crowbar ext install jira"}]
      uninstall: [{type: run, command: "${PARENT_PATH}/crowbar ext uninstall jira"}]
`

type hostWithoutSomeManifests struct {
	*mocks.CloneOnlyHost
}

func (h hostWithoutSomeManifests) ResolveArrow(
	ctx context.Context,
	ns domain.Namespace,
) ([]byte, string, error) {
	data, filename, err := h.CloneOnlyHost.ResolveArrow(ctx, ns)
	if errors.Is(err, resolver.ErrFetchFailed) {
		return nil, "", resolver.ErrManifestNotFound
	}
	return data, filename, err
}

func TestReleases_OneWithoutAManifestIsPassedOverAtEveryCheck(
	t *testing.T,
) {
	const jira = domain.Namespace("github.com/acme/crowbar-jira@stable")
	host := hostWithoutSomeManifests{&mocks.CloneOnlyHost{
		Manifests: map[string][]byte{"v1.0.0": []byte(jiraRelease), "v2.0.0": []byte(jiraRelease)},
		Snapshot:  domain.RefSnapshot{Tags: map[string]string{"v1.0.0": "c1", "v2.0.0": "c2", "v3.0.0": "c3"}},
	}}
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	v, err := vault.New(t.TempDir(), t.TempDir(), time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	cat, err := arrowRepo.New(db, newTestAsynxArrow(t), v, manifold.NewWithResolvers(host, host, nil), &recordingHub{})
	require.NoError(t, err)
	installed := domain.Resolved{Ref: "v1.0.0", Commit: "c1", Fingerprint: "c1"}
	require.NoError(t, cat.Adopt(t.Context(), jira, domain.SelectorOrderedChannel, installed, []byte(jiraRelease), "arrow.yaml"))

	for _, check := range []string{"the first check", "the second check"} {
		available, err := cat.CheckAvailable(t.Context(), jira)

		require.NoError(t, err, check)
		assert.Equal(t, &domain.Available{Ref: "v2.0.0", Commit: "c2"}, available, check)
	}
}
