package discovery_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
)

const crowbar = domain.Namespace("github.com/char2cs/crowbar")

func manifests(
	found map[domain.Namespace]*domain.Extends,
) *stubManifold {
	return &stubManifold{resolve: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, []byte, string, error) {
		return &domain.Arrow{
			ArrowMeta: domain.ArrowMeta{Name: ns.String()},
			Extending: domain.Extending{Extends: found[ns.BareNamespace()]},
		}, []byte("schema: arrow@v0\n"), "ARROW.md", nil
	}}
}

func TestDiscoverExtensions(
	t *testing.T,
) {
	accepting := []domain.Arrow{{
		Namespace: crowbar + "@stable",
		Extending: domain.Extending{Extensions: []domain.ExtensionType{{Key: "extension"}, {Key: "theme"}}},
	}}
	found := map[domain.Namespace]*domain.Extends{
		"github.com/a/jira":   {Arrow: crowbar, Type: "extension"},
		"github.com/a/dark":   {Arrow: crowbar, Type: "theme"},
		"github.com/a/other":  {Arrow: crowbar, Type: "plugin"},
		"github.com/a/fork":   {Arrow: "github.com/fork/crowbar", Type: "extension"},
		"github.com/a/normal": nil,
	}
	testCases := []struct {
		name    string
		kind    string
		library []domain.Arrow
		want    []domain.Namespace
	}{
		{name: "those it accepts", library: accepting, want: []domain.Namespace{"github.com/a/jira", "github.com/a/dark"}},
		{name: "one type", kind: "theme", library: accepting, want: []domain.Namespace{"github.com/a/dark"}},
		{name: "the parent isn't here", want: []domain.Namespace{"github.com/a/jira", "github.com/a/dark", "github.com/a/other"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			p := &stubProvider{host: "github.com", queries: make(chan provider.SearchRequest, 1)}
			for ns := range found {
				p.candidates = append(p.candidates, candidate(ns.String(), "main"))
			}
			d := newDiscovery(t, []provider.Provider{p}, manifests(found), newVault(t), neverKnown, func(cfg *discovery.Config) {
				cfg.Library = func(context.Context, domain.Namespace) ([]domain.Arrow, error) { return tc.library, nil }
			})
			var got collector

			outcome, err := d.DiscoverExtensions(context.Background(), discovery.ExtensionQuery{Text: "dark", Parent: crowbar, Type: tc.kind}, got.emit)

			require.NoError(t, err)
			var names []domain.Namespace
			for _, result := range got.all() {
				names = append(names, result.Namespace)
			}
			assert.ElementsMatch(t, tc.want, names)
			assert.Equal(t, len(found), outcome.Found)
			assert.Equal(t, len(tc.want), outcome.Verified)
			assert.Equal(t, len(found)-len(tc.want), outcome.Skipped)
			asked := <-p.queries
			assert.Equal(t, []string{"quiver-ext-crowbar"}, asked.Topics)
			assert.Equal(t, "dark", asked.Text)
		})
	}
}

func TestDiscoverExtensions_LibraryCannotBeRead(
	t *testing.T,
) {
	boom := errors.New("disk")
	d := newDiscovery(t, nil, manifests(nil), newVault(t), neverKnown, func(cfg *discovery.Config) {
		cfg.Library = func(context.Context, domain.Namespace) ([]domain.Arrow, error) { return nil, boom }
	})

	_, err := d.DiscoverExtensions(context.Background(), discovery.ExtensionQuery{Text: "dark", Parent: crowbar}, func(discovery.Result) {})

	assert.ErrorIs(t, err, boom)
}
