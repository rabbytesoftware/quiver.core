package rowremoval

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestRelativesOf(
	t *testing.T,
) {
	const (
		server = domain.Namespace("github.com/acme/server@stable")
		older  = domain.Namespace("github.com/acme/server@v1.*")
		maps   = domain.Namespace("github.com/acme/maps@stable")
		pinned = domain.Namespace("github.com/acme/maps@v1.0.0")
		skins  = domain.Namespace("github.com/acme/skins@stable")
	)
	extending := func(ns domain.Namespace) domain.Arrow {
		return domain.Arrow{Namespace: ns, Extends: &domain.Extends{Arrow: server.BareNamespace()}}
	}
	other := domain.Arrow{Namespace: skins, Extends: &domain.Extends{Arrow: "github.com/acme/site"}}
	testCases := []struct {
		name    string
		linked  []domain.Namespace
		library []domain.Arrow
		going   []domain.Namespace
		staying []domain.Namespace
	}{
		{"none", nil, []domain.Arrow{{Namespace: server}, other}, nil, nil},
		{"one that was only added", nil, []domain.Arrow{{Namespace: server}, extending(maps)}, []domain.Namespace{maps}, nil},
		{"one that was installed once", []domain.Namespace{maps}, []domain.Arrow{{Namespace: server}, extending(maps)}, []domain.Namespace{maps}, nil},
		{"one in two versions", []domain.Namespace{maps}, []domain.Arrow{{Namespace: server}, extending(pinned), extending(maps)}, []domain.Namespace{maps, pinned}, nil},
		{"another version of the parent stays", []domain.Namespace{maps}, []domain.Arrow{{Namespace: server}, {Namespace: older}, extending(maps), extending(pinned)}, nil, []domain.Namespace{maps}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			found := relativesOf(server, tc.linked, tc.library)

			assert.ElementsMatch(t, tc.going, found.going)
			assert.ElementsMatch(t, tc.staying, found.staying())
			assert.Subset(t, found.concerned, tc.linked)
		})
	}
}
