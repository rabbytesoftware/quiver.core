package vault

import "github.com/rabbytesoftware/quiver.core/internal/domain"

func FolderName(
	ns domain.Namespace,
) string {
	return encodeNS(ns)
}
