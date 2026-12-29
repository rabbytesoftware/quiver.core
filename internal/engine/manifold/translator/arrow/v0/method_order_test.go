package v0_test

import (
	"slices"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	v0 "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0"
)

func TestSelectTarget_MethodOrder_BaseFirst(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base":   {MethodOrder: []string{"zip", "backup"}},
		"_middle": {Base: "_base", MethodOrder: []string{"seed", "backup"}},
		"linux/*": {Base: "_middle", MethodOrder: []string{"zip", "audit"}},
	})

	target, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"zip", "backup", "seed", "audit"}
	if !slices.Equal(target.MethodOrder, want) {
		t.Fatalf("MethodOrder = %v, want %v", target.MethodOrder, want)
	}
}
