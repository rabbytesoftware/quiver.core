package browser

import "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"

type person interface {
	isNamed(
		word string,
	) bool
	isIt(
		entry proclist.Entry,
	) bool
	isCalledLike(
		entry proclist.Entry,
	) bool
}
