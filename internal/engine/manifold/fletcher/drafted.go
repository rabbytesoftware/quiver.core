package fletcher

import (
	"fmt"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

func DraftedElsewhere(
	arrow *domain.Arrow,
	ref string,
) bool {
	if arrow.Namespace == "" || ref == "" || arrow.Origin() != domain.ArrowOriginInferred {
		return false
	}
	return arrow.Namespace.Ref() != ref && !strings.EqualFold(arrow.Namespace.Ref(), ref)
}

func NotARelease(
	arrow *domain.Arrow,
) error {
	return fmt.Errorf("drafted from %s: %w: %w",
		arrow.Namespace.Ref(), resolver.ErrManifestNotFound, NotFletchableError{Reason: ReasonNotARelease})
}
