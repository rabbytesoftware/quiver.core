package extensionfit_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

func TestClosestFit(
	t *testing.T,
) {
	other, same := parentAt("github.com/fork/crowbar@stable"), parentAt(crowbar+"@stable")
	bare := domain.Arrow{Namespace: crowbar + "@nightly"}
	testCases := []struct {
		name    string
		parents []domain.Arrow
		want    []extensionfit.Problem
	}{
		{name: "no version", want: []extensionfit.Problem{{Rule: extensionfit.RuleOtherParent}, {Rule: extensionfit.RuleUnknownType}}},
		{name: "one version that accepts it", parents: []domain.Arrow{same}},
		{name: "the last version accepts it", parents: []domain.Arrow{bare, other, same}},
		{name: "the first version accepts it", parents: []domain.Arrow{same, bare}},
		{name: "none accepts it, the closest counts", parents: []domain.Arrow{{}, bare}, want: []extensionfit.Problem{{Rule: extensionfit.RuleUnknownType}}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			extension := jira("extension", func(*domain.Arrow, *domain.Target) {})

			assert.Equal(t, tc.want, extensionfit.ClosestFit(tc.parents, extension, domain.OSLinuxAMD64))
		})
	}
}
