package acceptance_test

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type library struct {
	rows []domain.Arrow
	err  error
}

func (l library) Versions(
	_ context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	if ns != crowbar {
		return nil, l.err
	}
	return l.rows, l.err
}

type anyRows struct {
	library
}

func (a anyRows) Versions(
	context.Context,
	domain.Namespace,
) ([]domain.Arrow, error) {
	return a.rows, a.err
}
