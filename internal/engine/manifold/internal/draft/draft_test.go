package draft_test

import (
	"errors"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/internal/draft"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

func drafted(
	ns domain.Namespace,
) *domain.Arrow {
	arrow := &domain.Arrow{Namespace: ns}
	arrow.Generator = &domain.ArrowGenerator{Name: "fletcher/1"}
	return arrow
}

func TestElsewhere(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		arrow *domain.Arrow
		ref   string
		want  bool
	}{
		{name: "drafted from another release", arrow: drafted("github.com/acme/tool@v1.2.0"), ref: "main", want: true},
		{name: "drafted from the ref", arrow: drafted("github.com/acme/tool@v1.2.0"), ref: "v1.2.0"},
		{name: "the ref in another case", arrow: drafted("github.com/acme/tool@V1.2.0"), ref: "v1.2.0"},
		{name: "no ref asked", arrow: drafted("github.com/acme/tool@v1.2.0")},
		{name: "draft names no ref", arrow: drafted(""), ref: "main"},
		{name: "written by its author", arrow: &domain.Arrow{Namespace: "github.com/acme/tool@v1.2.0"}, ref: "main"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := draft.Elsewhere(tc.arrow, tc.ref); got != tc.want {
				t.Fatalf("Elsewhere = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNotARelease_IsAMissingManifest(
	t *testing.T,
) {
	err := draft.NotARelease(drafted("github.com/acme/tool@v1.2.0"))

	if !errors.Is(err, resolver.ErrManifestNotFound) {
		t.Fatalf("expected ErrManifestNotFound, got %v", err)
	}
	var refused fletcher.NotFletchableError
	if !errors.As(err, &refused) || refused.Reason != fletcher.ReasonNotARelease {
		t.Fatalf("expected the reason %v, got %v", fletcher.ReasonNotARelease, err)
	}
}
