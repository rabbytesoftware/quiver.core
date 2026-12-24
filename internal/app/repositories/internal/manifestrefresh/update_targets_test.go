package manifestrefresh_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/manifestrefresh"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestUpdateTargets_AnswerOnlyOnceTheLifecycleIsSet(
	t *testing.T,
) {
	targets := manifestrefresh.NewUpdateTargets()
	target := domain.Available{Ref: "v1.1.0", Commit: "c2"}

	_, ok := targets.Lookup("github.com/u/r@stable")
	assert.False(t, ok)

	targets.Set(rememberedTarget(&target))
	got, ok := targets.Lookup("github.com/u/r@stable")
	assert.True(t, ok)
	assert.Equal(t, target, got)
}
