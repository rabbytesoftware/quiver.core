//go:build integration

package extensions_test

import (
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	fixtureHost   = "quiver.test"
	fixtureBranch = "master"
)

type searchedHost struct {
	kit.FakeHost

	topic string
	names []string
}

func (h *searchedHost) Host() string {
	return fixtureHost
}

func (h *searchedHost) CanSearch() bool {
	return true
}

func (h *searchedHost) Search(
	_ context.Context,
	request provider.SearchRequest,
) (candidates []provider.Candidate, err error) {
	if !slices.Contains(request.Topics, h.topic) {
		return nil, nil
	}
	for _, name := range h.names {
		candidates = append(candidates, provider.Candidate{
			Namespace: domain.Namespace(repository(name)), Name: name, Source: fixtureHost, DefaultBranch: fixtureBranch,
		})
	}
	return candidates, nil
}

func repository(
	name string,
) string {
	return fixtureHost + "/quiver-test/" + name
}
