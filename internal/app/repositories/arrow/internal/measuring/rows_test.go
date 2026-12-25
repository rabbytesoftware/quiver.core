package measuring

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type rows map[domain.Namespace]domain.Namespace

func (r rows) ResolveCatalogued(
	_ context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	row, ok := r[ns]
	if !ok {
		return "", fmt.Errorf("%s: %w", ns, apperrors.ErrNotFound)
	}
	return row, nil
}
