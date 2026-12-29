package fletcher

import (
	"fmt"
	"strings"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/fallback"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/gather"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/picker"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/hosts"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

const defaultFetchTimeout = 30 * time.Second

type (
	Fletcher = models.Fletcher
	Releases = models.Releases
)

func New(
	lookup hosts.Lookup,
	releases Releases,
	timeout time.Duration,
) Fletcher {
	if timeout == 0 {
		timeout = defaultFetchTimeout
	}
	lookup = hosts.Or(lookup)
	return fallback.New(lookup, releases, gather.New(lookup, picker.New(), releases, timeout))
}

func IsEarlierDraft(
	arrow domain.Arrow,
) bool {
	return gather.IsEarlierDraft(arrow)
}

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
