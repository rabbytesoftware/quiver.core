package vault

import (
	"net/url"
	"regexp"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

var cutFolderName = regexp.MustCompile(`^[^~]*%2F[^~]*%7e[0-9a-f]{32}$`)

func FolderName(
	ns domain.Namespace,
) string {
	return encodeNS(ns)
}

func IsFolderName(
	name string,
) bool {
	if len(name) <= maxNameLen && cutFolderName.MatchString(name) {
		return true
	}
	decoded, err := url.PathUnescape(name)
	if err != nil {
		return false
	}
	ns := domain.Namespace(decoded)
	return ns.Validate() == nil && FolderName(ns) == name
}
