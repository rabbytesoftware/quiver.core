package discovery_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestDiscoverExtensions_AsksForTheVersionsOfTheParentNamed(
	t *testing.T,
) {
	var asked []domain.Namespace
	parents := func(_ context.Context, parent domain.Namespace) ([]domain.Arrow, error) {
		asked = append(asked, parent)
		return nil, nil
	}
	d := extensionDiscovery(t, &stubProvider{host: "github.com"}, newVault(t), parents)

	outcome, err := d.DiscoverExtensions(t.Context(), discovery.ExtensionQuery{Text: "jira", Parent: crowbar}, nil)

	require.NoError(t, err)
	assert.Zero(t, outcome.Verified)
	assert.Equal(t, []domain.Namespace{crowbar}, asked)
}
