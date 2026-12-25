package vault

import (
	"net/url"
	"regexp"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

var cutFolderName = regexp.MustCompile(`^[^~]*%2F.*~[0-9a-f]{32}$`)

func FolderName(
	ns domain.Namespace,
) string {
	return pathsafe.CacheName(ns)
}

func IsFolderName(
	name string,
) bool {
	if len(name) <= pathsafe.LongestWritten && cutFolderName.MatchString(name) {
		return true
	}
	decoded, err := url.PathUnescape(name)
	if err != nil {
		return false
	}
	ns := domain.Namespace(decoded)
	return ns.Validate() == nil && FolderName(ns) == name
}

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
