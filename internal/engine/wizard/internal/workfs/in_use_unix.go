//go:build !windows

package workfs

func isInUse(
	_ error,
) bool {
	return false
}
