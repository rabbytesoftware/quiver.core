package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	windowsReserved      = `<>:"|?*\%`
	olderIdentityEscaped = windowsReserved + "/~"

	plainInName = "abcdefghijklmnopqrstuvwxyz0123456789._-+@="
	plainInPath = plainInName + "ABCDEFGHIJKLMNOPQRSTUVWXYZ%/"

	maxNameLen        = 96
	maxComponentLen   = 255
	hashedMarker      = "%7e"
	olderHashedMarker = "~"
	hashLen           = 32
)

func encodeNS(
	ns domain.Namespace,
) string {
	bare, ref, hasRef := strings.Cut(string(ns), "@")
	if !hasRef {
		return capName(encodePlain(bare), ns, hashedMarker)
	}
	return capName(encodePlain(bare)+"@"+encodeRefSegment(ref), ns, hashedMarker)
}

func olderEncodeNS(
	ns domain.Namespace,
) string {
	bare, ref, hasRef := strings.Cut(string(ns), "@")
	if !hasRef {
		return capName(url.PathEscape(bare), ns, olderHashedMarker)
	}
	return capName(url.PathEscape(bare)+"@"+olderEncodeRefSegment(ref), ns, olderHashedMarker)
}

func legacyEncodeNS(
	ns domain.Namespace,
) string {
	bare, ref, hasRef := strings.Cut(string(ns), "@")
	if !hasRef {
		return url.PathEscape(bare)
	}
	return url.PathEscape(bare) + "@" + strings.ReplaceAll(url.PathEscape(ref), ":", "%3A")
}

func encodePlain(
	text string,
) string {
	return escapedWhere(text, func(i int) bool { return strings.IndexByte(plainInName, text[i]) < 0 })
}

func escapedWhere(
	text string,
	mustEscape func(i int) bool,
) string {
	written := make([]string, len(text))
	for i := range written {
		written[i] = byteOf(text, i, mustEscape)
	}
	return strings.Join(written, "")
}

func byteOf(
	text string,
	i int,
	mustEscape func(i int) bool,
) string {
	if mustEscape(i) {
		return fmt.Sprintf("%%%02X", text[i])
	}
	return text[i : i+1]
}

func encodeRefSegment(
	ref string,
) string {
	kept, isCut := strings.CutSuffix(ref, ".")
	if !isCut {
		return encodePlain(ref)
	}
	return encodePlain(kept) + "%2E"
}

func olderEncodeRefSegment(
	ref string,
) string {
	return escapedWhere(ref, func(i int) bool { return olderMustEscape(ref[i], i == len(ref)-1) })
}

func olderMustEscape(
	c byte,
	last bool,
) bool {
	if c < 0x20 || c >= 0x7f || (c >= 'A' && c <= 'Z') || strings.IndexByte(olderIdentityEscaped, c) >= 0 {
		return true
	}
	return last && (c == '.' || c == ' ')
}

func capName(
	name string,
	ns domain.Namespace,
	marker string,
) string {
	if len(name) <= maxNameLen {
		return name
	}
	cut := maxNameLen - len(marker) - hashLen
	if i := strings.LastIndexByte(name[:cut], '%'); i >= cut-2 {
		cut = i
	}
	sum := sha256.Sum256([]byte(ns))
	return name[:cut] + marker + hex.EncodeToString(sum[:])[:hashLen]
}

func isHashed(
	name string,
) bool {
	return strings.Contains(name, hashedMarker) || strings.Contains(name, olderHashedMarker)
}

func escapeRefDir(
	ref string,
) string {
	components := strings.Split(ref, "/")
	for i, component := range components {
		components[i] = escapeComponent(component, i > 0)
	}
	return strings.Join(components, "/")
}

func escapeComponent(
	component string,
	standalone bool,
) string {
	return escapedWhere(component, func(i int) bool { return mustEscape(component, i, standalone) })
}

func mustEscape(
	component string,
	i int,
	standalone bool,
) bool {
	c := component[i]
	if c < 0x20 || strings.IndexByte(windowsReserved, c) >= 0 {
		return true
	}
	if i == len(component)-1 && (c == '.' || c == ' ') {
		return true
	}
	return i == 0 && standalone && isWindowsDeviceName(component)
}

func isWindowsDeviceName(
	component string,
) bool {
	stem, _, _ := strings.Cut(component, ".")
	stem = strings.ToUpper(stem)
	switch stem {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(stem) != 4 || (stem[:3] != "COM" && stem[:3] != "LPT") {
		return false
	}
	return stem[3] >= '1' && stem[3] <= '9'
}

func decodeNSDir(
	rel string,
) domain.Namespace {
	bare, ref, hasRef := strings.Cut(rel, "@")
	decodedBare, bareErr := url.PathUnescape(bare)
	decodedRef, refErr := url.PathUnescape(ref)
	if bareErr != nil || refErr != nil {
		return domain.Namespace(rel)
	}
	if !hasRef {
		return domain.Namespace(decodedBare)
	}
	return domain.Namespace(decodedBare + "@" + decodedRef)
}

func isPlainPath(
	rel string,
) bool {
	return strings.Trim(rel, plainInPath) == ""
}

func identityDir(
	ns domain.Namespace,
) string {
	bare, ref, hasRef := strings.Cut(string(ns), "@")
	folders := strings.Split(bare, domain.NamespaceSeparator)
	for i, folder := range folders {
		folders[i] = encodePlain(folder)
	}
	if !hasRef {
		return strings.Join(folders, domain.NamespaceSeparator)
	}
	last := len(folders) - 1
	folders[last] = capName(folders[last]+"@"+encodeRefSegment(ref), ns, hashedMarker)
	return strings.Join(folders, domain.NamespaceSeparator)
}

func earlierIdentityDirs(
	ns domain.Namespace,
) []string {
	current := identityDir(ns)
	dirs := slices.Compact([]string{olderIdentityDir(ns), legacyIdentityDir(ns), string(ns)})
	return slices.DeleteFunc(dirs, func(rel string) bool { return rel == current || isNameOfAnother(ns, rel) })
}

func isNameOfAnother(
	ns domain.Namespace,
	rel string,
) bool {
	return !isHashed(rel) && decodeNSDir(rel) != ns
}

func olderIdentityDir(
	ns domain.Namespace,
) string {
	bare, ref, hasRef := strings.Cut(string(ns), "@")
	if !hasRef {
		return bare
	}
	parent, repo := path.Split(bare)
	return parent + capName(repo+"@"+olderEncodeRefSegment(ref), ns, olderHashedMarker)
}

func legacyIdentityDir(
	ns domain.Namespace,
) string {
	bare, ref, hasRef := strings.Cut(string(ns), "@")
	if !hasRef {
		return bare
	}
	return bare + "@" + escapeRefDir(ref)
}
