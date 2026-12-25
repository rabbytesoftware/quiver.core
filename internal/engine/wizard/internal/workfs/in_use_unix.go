//go:build !windows

package workfs

func reasonOf(
	_ error,
) error {
	return nil
}
