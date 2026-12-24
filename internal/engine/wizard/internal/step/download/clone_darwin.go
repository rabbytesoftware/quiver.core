package download

import "golang.org/x/sys/unix"

func clone(
	from string,
	to string,
) error {
	return unix.Clonefile(from, to, unix.CLONE_NOFOLLOW)
}
