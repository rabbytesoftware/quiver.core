package pathsafe

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

const (
	windowsReserved  = `<>:"|?*\%`
	identityReserved = windowsReserved + "/~"

	LongestName = 255
	CutMark     = "~"

	longestWritten = 96
	digestLen      = 32
)

func CacheName(
	ns domain.Namespace,
) string {
	bare, ref, hasRef := strings.Cut(string(ns), "@")
	if !hasRef {
		return cut(url.PathEscape(bare), ns)
	}
	return cut(url.PathEscape(bare)+"@"+segment(ref), ns)
}

func EarlierCacheName(
	ns domain.Namespace,
) string {
	bare, ref, hasRef := strings.Cut(string(ns), "@")
	if !hasRef {
		return url.PathEscape(bare)
	}
	return url.PathEscape(bare) + "@" + strings.ReplaceAll(url.PathEscape(ref), ":", "%3A")
}

func Folder(
	ns domain.Namespace,
) string {
	bare, ref, hasRef := strings.Cut(string(ns), "@")
	if !hasRef {
		return bare
	}
	parent, repo := path.Split(bare)
	return parent + cut(repo+"@"+segment(ref), ns)
}

func EarlierFolders(
	ns domain.Namespace,
) []string {
	current := Folder(ns)
	folders := slices.Compact([]string{escapedFolder(ns), string(ns)})
	return slices.DeleteFunc(folders, func(folder string) bool {
		return folder == current || !folderrecord.IsArrowFolder(folder)
	})
}

func Folders(
	ns domain.Namespace,
) []string {
	return append([]string{Folder(ns)}, EarlierFolders(ns)...)
}

func NamespaceOf(
	folder string,
) domain.Namespace {
	bare, ref, hasRef := strings.Cut(folder, "@")
	if !hasRef {
		return domain.Namespace(folder)
	}
	components := strings.Split(ref, "/")
	for i, component := range components {
		decoded, err := url.PathUnescape(component)
		if err != nil {
			return domain.Namespace(folder)
		}
		components[i] = decoded
	}
	return domain.Namespace(bare + "@" + strings.Join(components, "/"))
}

func IsCut(
	name string,
) bool {
	return strings.Contains(name, CutMark)
}

func cut(
	name string,
	ns domain.Namespace,
) string {
	if len(name) <= longestWritten {
		return name
	}
	end := longestWritten - len(CutMark) - digestLen
	if i := strings.LastIndexByte(name[:end], '%'); i >= end-2 {
		end = i
	}
	digest := sha256.Sum256([]byte(ns))
	return name[:end] + CutMark + hex.EncodeToString(digest[:])[:digestLen]
}

func segment(
	ref string,
) string {
	written := strings.Builder{}
	for i := range len(ref) {
		written.WriteString(escapedIf(isUnsafe(ref[i], i == len(ref)-1), ref[i]))
	}
	return written.String()
}

func escapedIf(
	isEscaped bool,
	c byte,
) string {
	if isEscaped {
		return fmt.Sprintf("%%%02X", c)
	}
	return string([]byte{c})
}

func isUnsafe(
	c byte,
	isLast bool,
) bool {
	if c < 0x20 || c >= 0x7f || (c >= 'A' && c <= 'Z') || strings.IndexByte(identityReserved, c) >= 0 {
		return true
	}
	return isLast && (c == '.' || c == ' ')
}

func escapedFolder(
	ns domain.Namespace,
) string {
	bare, ref, hasRef := strings.Cut(string(ns), "@")
	if !hasRef {
		return bare
	}
	return bare + "@" + escapedRef(ref)
}

func escapedRef(
	ref string,
) string {
	components := strings.Split(ref, "/")
	for i, component := range components {
		components[i] = escapedComponent(component, i > 0)
	}
	return strings.Join(components, "/")
}

func escapedComponent(
	component string,
	isAlone bool,
) string {
	written := strings.Builder{}
	for i := range len(component) {
		written.WriteString(escapedIf(wasUnsafe(component, i, isAlone), component[i]))
	}
	return written.String()
}

func wasUnsafe(
	component string,
	i int,
	isAlone bool,
) bool {
	c := component[i]
	if c < 0x20 || strings.IndexByte(windowsReserved, c) >= 0 {
		return true
	}
	if i == len(component)-1 && (c == '.' || c == ' ') {
		return true
	}
	return i == 0 && isAlone && isWindowsDevice(component)
}

func isWindowsDevice(
	component string,
) bool {
	stem, _, _ := strings.Cut(component, ".")
	stem = strings.ToUpper(stem)
	if slices.Contains([]string{"CON", "PRN", "AUX", "NUL"}, stem) {
		return true
	}
	if len(stem) != 4 || (stem[:3] != "COM" && stem[:3] != "LPT") {
		return false
	}
	return stem[3] >= '1' && stem[3] <= '9'
}
