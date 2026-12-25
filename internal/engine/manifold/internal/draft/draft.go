package draft

import (
	"fmt"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

func NotARelease(
	arrow *domain.Arrow,
) error {
	return fmt.Errorf("drafted from %s: %w: %w",
		arrow.Namespace.Ref(), resolver.ErrManifestNotFound, fletcher.NotFletchableError{Reason: fletcher.ReasonNotARelease})
}

func Elsewhere(
	arrow *domain.Arrow,
	ref string,
) bool {
	if arrow.Namespace == "" || ref == "" || arrow.Origin() != domain.ArrowOriginInferred {
		return false
	}
	return arrow.Namespace.Ref() != ref && !strings.EqualFold(arrow.Namespace.Ref(), ref)
}
