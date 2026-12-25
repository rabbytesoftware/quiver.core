package discovery_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const crowbar = domain.Namespace("github.com/char2cs/crowbar")

func crowbarAlone(
	context.Context,
	domain.Namespace,
) ([]domain.Arrow, error) {
	rules := map[string]domain.StepRule{"install": {Run: []string{"add *"}}}
	return []domain.Arrow{{
		Namespace:  crowbar + "@stable",
		Extensions: []domain.ExtensionType{{Key: "extension", Rules: rules}, {Key: "theme", Rules: rules}},
	}}, nil
}

func extensionServed(
	parent domain.Namespace,
	extensionType string,
	command string,
) *domain.Arrow {
	return &domain.Arrow{
		Extends: &domain.Extends{Arrow: parent, Type: extensionType},
		Targets: map[domain.OS]domain.Target{domain.CurrentOS(): {
			Lifecycle: domain.TargetLifecycle{Install: step.StepList{step.NewRunStep("", command, false, "", true)}},
		}},
	}
}

func hostedArrows() map[domain.Namespace]*domain.Arrow {
	return map[domain.Namespace]*domain.Arrow{
		"github.com/acme/jira":     extensionServed(crowbar, "extension", "add jira"),
		"github.com/acme/dark":     extensionServed(crowbar, "theme", "add dark"),
		"github.com/acme/forked":   extensionServed("github.com/fork/crowbar", "extension", "add forked"),
		"github.com/acme/refused":  extensionServed(crowbar, "extension", "add x; id"),
		"github.com/acme/unknown":  extensionServed(crowbar, "skin", "add skin"),
		"github.com/acme/whole":    {},
		"github.com/acme/nowhere":  nil,
		"github.com/acme/versions": extensionServed(crowbar+"@stable", "extension", "add versions"),
	}
}

func extensionDiscovery(
	t *testing.T,
	host *stubProvider,
	index vault.Vault,
	parents discovery.ParentsFn,
) discovery.Discovery {
	t.Helper()
	served := hostedArrows()
	for ns := range served {
		host.candidates = append(host.candidates, candidate(ns.String(), "main"))
	}
	hosted := &stubManifold{resolve: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, []byte, string, error) {
		arrow := served[ns.BareNamespace()]
		if arrow == nil {
			return nil, nil, "", resolver.ErrNotFound
		}
		return new(*arrow), []byte("schema: arrow@v0\n"), "ARROW.md", nil
	}}
	d, err := discovery.New([]provider.Provider{host}, hosted, index, neverKnown, parents, discovery.Config{
		Topics:           []string{"quiver-arrow"},
		PerProviderLimit: 25,
		Unmarked:         discovery.UnmarkedConfig{ProbeLimit: 10},
	})
	require.NoError(t, err)
	return d
}

func TestDiscoverExtensions(
	t *testing.T,
) {
	testCases := []struct {
		name          string
		extensionType string
		want          []domain.Namespace
	}{
		{name: "every type", want: []domain.Namespace{"github.com/acme/dark", "github.com/acme/jira"}},
		{name: "one type", extensionType: "theme", want: []domain.Namespace{"github.com/acme/dark"}},
		{name: "a type the parent does not have", extensionType: "skin"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			host := &stubProvider{host: "github.com", queries: make(chan provider.SearchRequest, 4)}
			var found collector

			index := newVault(t)
			outcome, err := extensionDiscovery(t, host, index, crowbarAlone).DiscoverExtensions(
				t.Context(), discovery.ExtensionQuery{Text: "  jira ", Parent: crowbar, Type: tc.extensionType}, found.emit,
			)

			require.NoError(t, err)
			close(host.queries)
			assert.Equal(t, provider.SearchRequest{Text: "jira", Topics: []string{"quiver-ext-crowbar"}, Limit: 25}, <-host.queries)
			assert.Empty(t, host.queries)
			assert.Equal(t, tc.want, namespacesFound(found.all()))
			assert.Equal(t, tc.want, namespacesKept(t, index))
			total := len(hostedArrows())
			assert.Equal(t, discovery.Outcome{
				Found: total, Verified: len(tc.want), Skipped: total - len(tc.want),
				Providers: []discovery.ProviderOutcome{{Host: "github.com", OK: true, Returned: total, Pass: discovery.PassTagged}},
			}, outcome)
		})
	}
}

func namespacesKept(
	t *testing.T,
	index vault.Vault,
) (kept []domain.Namespace) {
	t.Helper()
	for _, ns := range slices.Sorted(maps.Keys(hostedArrows())) {
		_, err := index.GetArrow(t.Context(), ns+"@main")
		if err != nil {
			continue
		}
		kept = append(kept, ns)
	}
	return kept
}

func namespacesFound(
	results []discovery.Result,
) (found []domain.Namespace) {
	for _, result := range results {
		found = append(found, result.Namespace)
	}
	slices.SortFunc(found, func(a, b domain.Namespace) int { return strings.Compare(a.String(), b.String()) })
	return found
}

func TestDiscoverExtensions_Refused(
	t *testing.T,
) {
	unread := errors.New("the host does not answer")
	testCases := []struct {
		name    string
		text    string
		parents discovery.ParentsFn
		want    error
	}{
		{name: "no words", text: "  ", parents: crowbarAlone, want: apperrors.ErrSearchWordsRequired},
		{
			name:    "the parent cannot be read",
			text:    "jira",
			parents: func(context.Context, domain.Namespace) ([]domain.Arrow, error) { return nil, unread },
			want:    unread,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			host := &stubProvider{host: "github.com", queries: make(chan provider.SearchRequest, 1)}

			outcome, err := extensionDiscovery(t, host, newVault(t), tc.parents).DiscoverExtensions(
				t.Context(), discovery.ExtensionQuery{Text: tc.text, Parent: crowbar}, nil,
			)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, discovery.Outcome{}, outcome)
			assert.Empty(t, host.queries)
		})
	}
}

func TestDiscover_ExtensionWithTheGeneralTopic_IsFoundAsWell(
	t *testing.T,
) {
	host := &stubProvider{host: "github.com"}
	var found collector

	_, err := extensionDiscovery(t, host, newVault(t), crowbarAlone).Discover(t.Context(), "jira", found.emit)

	require.NoError(t, err)
	assert.Contains(t, namespacesFound(found.all()), domain.Namespace("github.com/acme/jira"))
}
