package plan_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/plan"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestToTarget_WritesTheTargetIntoTheJob(
	t *testing.T,
) {
	target := domain.Available{Ref: "v2", Commit: "c2"}
	asked := downloadjob.Job{ID: "a", Namespace: "github.com/user/app@stable", Variables: map[string]string{"PORT": "80"}}
	toPlan := plan.ToTarget(func(
		_ context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (domain.Available, bool, error) {
		assert.Equal(t, asked.Namespace, ns)
		assert.Equal(t, asked.Variables, vars)
		return target, true, assert.AnError
	})

	planned, needed, err := toPlan(t.Context(), asked)

	want := asked
	want.Target = target
	assert.Equal(t, want, planned)
	assert.True(t, needed)
	assert.ErrorIs(t, err, assert.AnError)
}
