package recording

import "os"

func WithoutLinks(
	r Recording,
	rename func(
		from string,
		to string,
	) error,
) {
	own := r.(*recording)
	own.link = func(from, to string) error {
		return &os.LinkError{Op: "link", Old: from, New: to, Err: os.ErrPermission}
	}
	own.rename = rename
}
