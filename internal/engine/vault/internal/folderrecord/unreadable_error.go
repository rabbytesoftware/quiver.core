package folderrecord

import (
	"errors"
	"fmt"
)

var ErrUnreadable = errors.New("the list of arrow folders can't be read")

type UnreadableError struct {
	Path   string
	Backup string
	Cause  error
}

func (e *UnreadableError) Error() string {
	return fmt.Sprintf(
		"%s: %s: %s; put a good copy back in its place, such as %s, and don't delete either of them",
		ErrUnreadable, e.Path, e.Cause, e.Backup,
	)
}

func (e *UnreadableError) Unwrap() []error {
	return []error{ErrUnreadable, e.Cause}
}

func (e *UnreadableError) Detail() map[string]any {
	return map[string]any{"path": e.Path, "backup": e.Backup}
}
