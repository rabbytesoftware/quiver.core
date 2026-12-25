package runtime

import "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/naming"

type Names = naming.Naming

func NewNames(
	starter naming.Starter,
	folders naming.Folders,
) Names {
	return naming.New(starter, folders)
}
