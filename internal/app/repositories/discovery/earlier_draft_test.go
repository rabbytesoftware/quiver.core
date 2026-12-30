package discovery_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func draftedBy(
	generator []byte,
) (*domain.Arrow, error) {
	meta := domain.ArrowMeta{Name: "by " + string(generator), Generator: &domain.ArrowGenerator{Name: string(generator)}}
	return &domain.Arrow{ArrowMeta: meta}, nil
}

func TestBrowse_AnEarlierDraft(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		found     []string
		cached    map[domain.Namespace]string
		budget    int
		want      int
		resolve   resolveFunc
		asked     []domain.Namespace
		wantNames map[domain.Namespace]string
	}{
		{
			name:      "gives way to the one of now beside it, without a request",
			found:     []string{"a"},
			cached:    map[domain.Namespace]string{"github.com/acme/a@v1": "fletcher/1", "github.com/acme/a@v2": "fletcher/2"},
			budget:    1,
			want:      1,
			resolve:   resolvesTo("again"),
			wantNames: map[domain.Namespace]string{"github.com/acme/a": "by fletcher/2"},
		},
		{
			name:      "is made again though the wanted number is there",
			found:     []string{"a"},
			cached:    map[domain.Namespace]string{"github.com/acme/a@v1": "fletcher/1"},
			budget:    1,
			want:      1,
			resolve:   resolvesTo("again"),
			asked:     []domain.Namespace{"github.com/acme/a@main"},
			wantNames: map[domain.Namespace]string{"github.com/acme/a": "again"},
		},
		{
			name:      "stays when it can't be made again",
			found:     []string{"a"},
			cached:    map[domain.Namespace]string{"github.com/acme/a@v1": "fletcher/1"},
			budget:    1,
			want:      1,
			resolve:   notFound,
			asked:     []domain.Namespace{"github.com/acme/a@main"},
			wantNames: map[domain.Namespace]string{"github.com/acme/a": "by fletcher/1"},
		},
		{
			name:      "leaves the budget to a repository nobody has seen",
			found:     []string{"a", "b"},
			cached:    map[domain.Namespace]string{"github.com/acme/a@v1": "fletcher/1"},
			budget:    1,
			want:      2,
			resolve:   resolvesTo("new"),
			asked:     []domain.Namespace{"github.com/acme/b@main"},
			wantNames: map[domain.Namespace]string{"github.com/acme/a": "by fletcher/1", "github.com/acme/b": "new"},
		},
		{
			name:      "has the budget no new repository was asked with",
			found:     []string{"a", "b"},
			cached:    map[domain.Namespace]string{"github.com/acme/a@v1": "fletcher/1"},
			budget:    1,
			want:      1,
			resolve:   resolvesTo("again"),
			asked:     []domain.Namespace{"github.com/acme/a@main"},
			wantNames: map[domain.Namespace]string{"github.com/acme/a": "again"},
		},
		{
			name:      "is one of those the budget is enough for",
			found:     []string{"a", "b"},
			cached:    map[domain.Namespace]string{"github.com/acme/a@v1": "fletcher/1", "github.com/acme/b@v1": "fletcher/1"},
			budget:    1,
			want:      2,
			resolve:   resolvesTo("again"),
			asked:     []domain.Namespace{"github.com/acme/a@main"},
			wantNames: map[domain.Namespace]string{"github.com/acme/a": "again", "github.com/acme/b": "by fletcher/1"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			v := newVault(t)
			for ns, generator := range tc.cached {
				require.NoError(t, v.PutArrow(t.Context(), ns, vault.ManifestFile{Content: []byte(generator), Filename: "ARROW.md"}))
			}
			m := &stubManifold{resolve: tc.resolve, parse: draftedBy}
			d := newDiscovery(t, []provider.Provider{browseProvider(tc.found...)}, m, v, neverKnown, nil)
			names := map[domain.Namespace]string{}

			outcome, err := d.Browse(t.Context(), discovery.BrowseRequest{
				Sources: []discovery.BrowseSource{browseSource("github")},
				Budget:  tc.budget,
				Want:    tc.want,
			}, func(result discovery.Result) { names[result.Namespace] = result.Arrow.Name })

			require.NoError(t, err)
			assert.Equal(t, tc.asked, m.requests())
			assert.Equal(t, tc.wantNames, names)
			assert.Equal(t, len(tc.wantNames), outcome.Verified)
			assert.Len(t, outcome.Order, len(tc.found))
		})
	}
}
