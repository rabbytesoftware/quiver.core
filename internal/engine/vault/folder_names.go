package vault

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

func folderNames(
	ns domain.Namespace,
) []string {
	return append([]string{pathsafe.Folder(ns)}, earlierFolderNames(ns)...)
}

func earlierFolderNames(
	ns domain.Namespace,
) []string {
	return slices.DeleteFunc(pathsafe.EarlierFolders(ns), func(folder string) bool {
		return !folderrecord.IsArrowFolder(folder)
	})
}
