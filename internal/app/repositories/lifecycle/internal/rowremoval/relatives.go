package rowremoval

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type relatives struct {
	concerned []domain.Namespace
	going     []domain.Namespace
}

func relativesOf(
	parent domain.Namespace,
	linked []domain.Namespace,
	library []domain.Arrow,
) relatives {
	isOther := func(row domain.Arrow) bool {
		return row.Namespace != parent && row.Namespace.BareNamespace() == parent.BareNamespace()
	}
	if slices.ContainsFunc(library, isOther) {
		return relatives{concerned: linked}
	}
	going := slices.Clone(linked)
	for _, row := range library {
		if !extends(row, parent) || slices.Contains(going, row.Namespace) {
			continue
		}
		going = append(going, row.Namespace)
	}
	return relatives{concerned: going, going: going}
}

func extends(
	row domain.Arrow,
	parent domain.Namespace,
) bool {
	return row.Extends != nil && row.Extends.Arrow.BareNamespace() == parent.BareNamespace()
}

func (r relatives) staying() []domain.Namespace {
	return slices.DeleteFunc(slices.Clone(r.concerned), func(ns domain.Namespace) bool { return slices.Contains(r.going, ns) })
}
