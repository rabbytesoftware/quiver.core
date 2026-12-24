package browser

import "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"

type nobody struct{}

func (nobody) isNamed(
	string,
) bool {
	return false
}

func (nobody) isIt(
	proclist.Entry,
) bool {
	return false
}

func (nobody) isCalledLike(
	proclist.Entry,
) bool {
	return false
}
