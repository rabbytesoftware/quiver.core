package output

import (
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const storedMark = "_"

func stored(
	method string,
) string {
	if isLifecycle(storedMark + method) {
		return storedMark + method
	}
	return method
}

func shown(
	method string,
) string {
	if isLifecycle(method) {
		return strings.TrimPrefix(method, storedMark)
	}
	return method
}

func isLifecycle(
	method string,
) bool {
	return slices.Contains([]string{
		domain.MethodInstall,
		domain.MethodUninstall,
		domain.MethodUpdate,
		domain.MethodExecute,
		domain.MethodStop,
	}, method)
}
