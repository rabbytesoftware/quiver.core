//go:build darwin || windows

package proclist

func FolderOf(
	_ int,
) string {
	return ""
}
