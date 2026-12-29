//go:build integration && !linux

package kit

import "testing"

func CollectOrphans(
	_ *testing.T,
) (collect func(pid int)) {
	return func(int) {}
}
